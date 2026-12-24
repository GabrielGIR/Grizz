// Package api arma las rutas de /v1: junta los handlers de cada tema y les pone
// adelante el token y la validación del contrato.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/auth0/go-jwt-middleware/v3/validator"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/exportacion"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/usuarios"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/ventas"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/web"
)

// manejadores junta los de cada tema. Si falta alguna operación del contrato,
// no compila.
type manejadores struct {
	*deUsuarios
	*deNegocios
	*deInventario
	*deVentas
	*deAnalisis
	*deExportacion
}

// Un struct no puede tener dos campos embebidos con el mismo nombre, y todos los
// tipos se llaman Manejador. Con un alias, cada uno tiene el suyo.
type (
	deUsuarios    = usuarios.Manejador
	deNegocios    = negocios.Manejador
	deInventario  = inventario.Manejador
	deVentas      = ventas.Manejador
	deAnalisis    = analisis.Manejador
	deExportacion = exportacion.Manejador
)

var _ contrato.StrictServerInterface = manejadores{}

// Nueva arma el handler de /v1. Cada request pasa por: token, validación del
// contrato y, recién ahí, el handler.
func Nueva(bd *db.DB, tokens *validator.Validator) (http.Handler, error) {
	exigirToken, err := auth.Exigir(tokens)
	if err != nil {
		return nil, err
	}
	spec, err := contrato.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("leer el contrato: %w", err)
	}

	// Acá se enchufan los módulos: el núcleo los usa a través de interfaces.
	guardia := &acceso.Guardia{BD: bd}
	stock := &inventario.Manejador{Acceso: guardia}

	estricto := contrato.NewStrictHandlerWithOptions(
		manejadores{
			deUsuarios:    &usuarios.Manejador{BD: bd},
			deNegocios:    &negocios.Manejador{Acceso: guardia, Inventario: stock},
			deInventario:  stock,
			deVentas:      &ventas.Manejador{Acceso: guardia, Inventario: stock},
			deAnalisis:    &analisis.Manejador{Acceso: guardia, Catalogo: stock},
			deExportacion: &exportacion.Manejador{Acceso: guardia},
		},
		nil,
		contrato.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  escribirNoSeEntiende,
			ResponseErrorHandlerFunc: web.EscribirError,
		},
	)
	rutas := contrato.HandlerWithOptions(estricto, contrato.StdHTTPServerOptions{
		Middlewares:      []contrato.MiddlewareFunc{anotarRuta},
		ErrorHandlerFunc: escribirNoSeEntiende,
	})
	return web.Encadenar(rutas, exigirToken, validarContrato(spec)), nil
}

// anotarRuta deja en el log el patrón de la ruta (/v1/ventas/{id}) y no la URL,
// que tiene IDs y haría imposible agrupar.
func anotarRuta(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticion.Anotar(r.Context(), "ruta", r.Pattern)
		siguiente.ServeHTTP(w, r)
	})
}

// validarContrato rechaza los requests que no cumplen openapi.yaml. El código
// generado no lo hace: solo pasa el JSON a structs (ADR-0015).
func validarContrato(spec *openapi3.T) web.Middleware {
	return nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		Options: openapi3filter.Options{
			// El token ya lo validó auth.Exigir (ADR-0024).
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ nethttpmiddleware.ErrorHandlerOpts) {
			traducido := pedidoInvalido(err)
			// A la persona le llega qué campo revisar; quien programa necesita el motivo.
			// Reason y no Error(), que además copia el valor recibido.
			var esquema *openapi3.SchemaError
			if errors.As(err, &esquema) {
				slog.InfoContext(r.Context(), "pedido inválido", "campo", donde(esquema), "motivo", esquema.Reason, "request_id", peticion.ID(r.Context()))
			}
			web.EscribirError(w, r, traducido)
		},
	})
}

// pedidoInvalido traduce los errores de validación a algo que se pueda mostrar.
// Los que no conoce los deja como están: terminan en 500 y en el log.
func pedidoInvalido(err error) error {
	var (
		muyGrande *http.MaxBytesError
		pedido    *openapi3filter.RequestError
		esquema   *openapi3.SchemaError
	)
	switch {
	case errors.Is(err, routers.ErrPathNotFound):
		return problema.Nuevo(http.StatusNotFound, "ruta_inexistente", "esa ruta no existe")
	case errors.Is(err, routers.ErrMethodNotAllowed):
		return problema.Nuevo(http.StatusMethodNotAllowed, "metodo_no_permitido", "esa ruta no admite ese método")
	case errors.As(err, &muyGrande):
		return err // lo traduce web.EscribirError
	case errors.As(err, &esquema):
		return problema.Nuevo(http.StatusBadRequest, "pedido_invalido", loQueEstaMal(esquema))
	case errors.As(err, &pedido):
		return noSeEntiende
	}
	return err
}

var noSeEntiende = problema.Nuevo(http.StatusBadRequest, "pedido_invalido", "el pedido no cumple el contrato de la API")

// escribirNoSeEntiende atiende los errores del código generado al leer los
// parámetros o el cuerpo. Casi nunca corre, porque la validación va antes.
func escribirNoSeEntiende(w http.ResponseWriter, r *http.Request, _ error) {
	web.EscribirError(w, r, noSeEntiende)
}

func donde(e *openapi3.SchemaError) string {
	ruta := ""
	for i, parte := range e.JSONPointer() {
		if i > 0 {
			ruta += "."
		}
		ruta += parte
	}
	return ruta
}

// loQueEstaMal dice qué campo revisar y por qué, sin el inglés ni las expresiones
// regulares del validador.
func loQueEstaMal(e *openapi3.SchemaError) string {
	motivo := "no es un valor válido"
	switch e.SchemaField {
	case "required":
		motivo = "falta completarlo"
	case "minLength":
		motivo = "no puede quedar vacío"
	case "maxLength":
		motivo = fmt.Sprintf("puede tener hasta %d caracteres", *e.Schema.MaxLength)
	case "minItems":
		motivo = "no puede quedar vacío"
	case "maxItems":
		motivo = fmt.Sprintf("puede haber hasta %d", *e.Schema.MaxItems)
	}
	if campo := donde(e); campo != "" {
		return campo + ": " + motivo
	}
	return "un dato del pedido " + motivo
}
