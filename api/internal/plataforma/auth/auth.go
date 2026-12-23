// Package auth valida el token de cada request y deja en el contexto quién es.
package auth

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	jwtmiddleware "github.com/auth0/go-jwt-middleware/v3"
	"github.com/auth0/go-jwt-middleware/v3/core"
	"github.com/auth0/go-jwt-middleware/v3/jwks"
	"github.com/auth0/go-jwt-middleware/v3/validator"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/web"
)

// Identidad es quién hace el request, según su token.
type Identidad struct {
	Sub    string // ID de la cuenta en Auth0
	Email  string // en minúsculas
	Nombre string
}

type claveIdentidad struct{}

// ConIdentidad devuelve un contexto con la identidad.
func ConIdentidad(ctx context.Context, i Identidad) context.Context {
	return context.WithValue(ctx, claveIdentidad{}, i)
}

// DeContexto devuelve la identidad del request. Todos los handlers de /v1 están
// detrás de Exigir, así que si falta es un error de programación.
func DeContexto(ctx context.Context) (Identidad, error) {
	i, ok := ctx.Value(claveIdentidad{}).(Identidad)
	if !ok {
		return Identidad{}, errors.New("request sin identidad: falta el middleware auth.Exigir")
	}
	return i, nil
}

// claims son los datos que agrega la Action de Auth0 (ADR-0016). El prefijo lo
// exige Auth0, para no chocar con los nombres reservados.
type claims struct {
	Email  string `json:"https://grizz/email"`
	Nombre string `json:"https://grizz/nombre"`
}

// Validate la llama la librería después de comprobar la firma.
func (c *claims) Validate(context.Context) error {
	if strings.TrimSpace(c.Email) == "" {
		return errors.New("el token no trae email: revisar la Action post-login de Auth0")
	}
	return nil
}

// DeAuth0 valida tokens con las claves públicas que publica Auth0. Las baja la
// primera vez que hacen falta y las guarda en memoria.
func DeAuth0(dominio, audiencia string) (*validator.Validator, error) {
	emisor := &url.URL{Scheme: "https", Host: dominio, Path: "/"}
	claves, err := jwks.NewCachingProvider(jwks.WithIssuerURL(emisor))
	if err != nil {
		return nil, fmt.Errorf("preparar las claves de Auth0: %w", err)
	}
	return nuevoValidador(claves.KeyFunc, emisor.String(), audiencia)
}

// Local valida tokens firmados con la clave de esta compu (ver local.go).
func Local(clave *rsa.PublicKey) (*validator.Validator, error) {
	return nuevoValidador(func(context.Context) (any, error) { return clave, nil }, emisorLocal, audienciaLocal)
}

func nuevoValidador(clave func(context.Context) (any, error), emisor, audiencia string) (*validator.Validator, error) {
	return validator.New(
		validator.WithKeyFunc(clave),
		// Fijar el algoritmo es parte de la seguridad: si lo eligiera el token,
		// uno firmado con HS256 usando la clave pública sería válido.
		validator.WithAlgorithm(validator.RS256),
		validator.WithIssuer(emisor),
		validator.WithAudience(audiencia),
		validator.WithCustomClaims(func() *claims { return &claims{} }),
	)
}

// Exigir deja pasar solo los requests con un token válido y pone la Identidad
// en el contexto. A los demás les responde 401.
func Exigir(v *validator.Validator) (web.Middleware, error) {
	mw, err := jwtmiddleware.New(
		jwtmiddleware.WithValidator(v),
		jwtmiddleware.WithDPoPMode(core.DPoPDisabled), // solo Bearer
		jwtmiddleware.WithErrorHandler(rechazar),
	)
	if err != nil {
		return nil, fmt.Errorf("preparar la validación del token: %w", err)
	}
	return func(siguiente http.Handler) http.Handler {
		return mw.CheckJWT(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			validados, err := jwtmiddleware.GetClaims[*validator.ValidatedClaims](r.Context())
			if err != nil {
				web.EscribirError(w, r, err)
				return
			}
			siguiente.ServeHTTP(w, r.WithContext(ConIdentidad(r.Context(), identidad(validados))))
		}))
	}, nil
}

func identidad(v *validator.ValidatedClaims) Identidad {
	propios, _ := v.CustomClaims.(*claims)
	i := Identidad{
		Sub:    v.RegisteredClaims.Subject,
		Email:  strings.ToLower(strings.TrimSpace(propios.Email)),
		Nombre: strings.TrimSpace(propios.Nombre),
	}
	if i.Nombre == "" { // quien se registra con email y contraseña puede no tenerlo
		i.Nombre = i.Email
	}
	return i
}

// rechazar responde al request que no trae un token válido. El motivo exacto va
// solo al log: al cliente no hay que contarle por qué falló su token.
func rechazar(w http.ResponseWriter, r *http.Request, err error) {
	var invalido *core.ValidationError
	if errors.As(err, &invalido) && invalido.Code == core.ErrorCodeJWKSFetchFailed {
		// El token puede estar bien: lo que falló es bajar las claves de Auth0.
		web.EscribirError(w, r, fmt.Errorf("bajar las claves de Auth0: %w", err))
		return
	}
	if !errors.Is(err, jwtmiddleware.ErrJWTMissing) {
		slog.WarnContext(r.Context(), "token rechazado", "request_id", peticion.ID(r.Context()), "error", err)
	}
	w.Header().Set("WWW-Authenticate", "Bearer")
	web.EscribirError(w, r, problema.Nuevo(http.StatusUnauthorized, "sin_sesion", "iniciá sesión de nuevo"))
}
