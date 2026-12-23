package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

var ana = Identidad{Sub: "local|ana", Email: "ana@ejemplo.com", Nombre: "Ana"}

func TestExigir(t *testing.T) {
	clave := nuevaClave(t)
	validador, err := Local(&clave.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	exigir, err := Exigir(validador)
	if err != nil {
		t.Fatal(err)
	}

	// firmar arma un token válido y deja cambiarle una cosa.
	firmar := func(con any, alg jwa.SignatureAlgorithm, cambiar func(*jwt.Builder)) string {
		b := jwt.NewBuilder().Issuer(emisorLocal).Audience([]string{audienciaLocal}).
			Subject(ana.Sub).Expiration(time.Now().Add(time.Hour)).
			Claim("https://grizz/email", " Ana@Ejemplo.com ").Claim("https://grizz/nombre", ana.Nombre)
		cambiar(b)
		token, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		firmado, err := jwt.Sign(token, jwt.WithKey(alg, con))
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + string(firmado)
	}
	igual := func(*jwt.Builder) {}
	rs256 := jwa.RS256()
	valido := firmar(clave, rs256, igual)
	partes := strings.Split(valido, ".")

	casos := map[string]struct {
		cabecera string
		entra    bool
	}{
		"válido":             {valido, true},
		"sin token":          {"", false},
		"no es un token":     {"Bearer hola", false},
		"de otra clave":      {firmar(nuevaClave(t), rs256, igual), false},
		"vencido":            {firmar(clave, rs256, func(b *jwt.Builder) { b.Expiration(time.Now().Add(-time.Hour)) }), false},
		"de otro emisor":     {firmar(clave, rs256, func(b *jwt.Builder) { b.Issuer("https://otro/") }), false},
		"para otra API":      {firmar(clave, rs256, func(b *jwt.Builder) { b.Audience([]string{"https://otra"}) }), false},
		"sin email":          {firmar(clave, rs256, func(b *jwt.Builder) { b.Claim("https://grizz/email", "") }), false},
		"con otro algoritmo": {firmar([]byte("una clave cualquiera de 32 bytes"), jwa.HS256(), igual), false},
		// {"alg":"none"}: el ataque clásico de sacarle la firma.
		"sin firma": {"Bearer eyJhbGciOiJub25lIn0." + partes[1] + ".", false},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			var vista Identidad
			h := exigir(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				vista, err = DeContexto(r.Context())
				if err != nil {
					t.Error(err)
				}
			}))
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if c.cabecera != "" {
				r.Header.Set("Authorization", c.cabecera)
			}
			resp := httptest.NewRecorder()
			h.ServeHTTP(resp, r)

			if c.entra {
				if resp.Code != http.StatusOK || vista != ana { // el email llega en minúsculas y sin espacios
					t.Errorf("estado %d, identidad %+v", resp.Code, vista)
				}
				return
			}
			if resp.Code != http.StatusUnauthorized || vista != (Identidad{}) {
				t.Errorf("estado = %d y el handler vio %+v, se esperaba 401 sin llegar al handler", resp.Code, vista)
			}
		})
	}
}

func TestDeContextoSinIdentidad(t *testing.T) {
	if _, err := DeContexto(t.Context()); err == nil {
		t.Error("sin identidad no dio error")
	}
}

func TestClaveLocalSeCreaUnaVez(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "carpeta", "clave.pem")
	primera, err := ClaveLocal(ruta)
	if err != nil {
		t.Fatal(err)
	}
	segunda, err := ClaveLocal(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if !primera.Equal(segunda) {
		t.Error("la segunda vez creó otra clave: los tokens ya firmados dejarían de servir")
	}
}

func nuevaClave(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return clave
}
