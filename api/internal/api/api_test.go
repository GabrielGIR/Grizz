package api_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/api"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/servidor"
)

// Prueba el servidor completo, desde el request HTTP hasta la base.
func TestVerMiUsuario(t *testing.T) {
	base := dbtest.Nueva(t)
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.Local(&clave.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := api.Nueva(bd, tokens)
	if err != nil {
		t.Fatal(err)
	}
	h := servidor.Nuevo(0, v1).Handler

	id, existente := base.CrearUsuario(t)
	mismoEmail := auth.Identidad{Sub: "google|" + id.String(), Email: existente.Email, Nombre: "Otra"}

	casos := []struct {
		nombre, metodo, ruta string
		quien                *auth.Identidad
		estado               int
		campo, valor         string
	}{
		{"una persona conocida", "GET", "/v1/me", &existente, 200, "id", id.String()},
		{"sin token", "GET", "/v1/me", nil, 401, "codigo", "sin_sesion"},
		{"el email es de otra cuenta", "GET", "/v1/me", &mismoEmail, 409, "codigo", "email_en_uso"},
		{"una ruta que no existe", "GET", "/v1/nada", &existente, 404, "codigo", "ruta_inexistente"},
		{"un método que no existe", "DELETE", "/v1/me", &existente, 405, "codigo", "metodo_no_permitido"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r := httptest.NewRequest(c.metodo, c.ruta, nil)
			if c.quien != nil {
				token, err := auth.FirmarLocal(clave, *c.quien, time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Authorization", "Bearer "+token)
			}
			resp := httptest.NewRecorder()
			h.ServeHTTP(resp, r)

			var cuerpo map[string]any
			if err := json.Unmarshal(resp.Body.Bytes(), &cuerpo); err != nil {
				t.Fatalf("la respuesta no es JSON: %q", resp.Body)
			}
			if resp.Code != c.estado || cuerpo[c.campo] != c.valor {
				t.Errorf("respuesta %d %v, se esperaba %d con %s = %q", resp.Code, cuerpo, c.estado, c.campo, c.valor)
			}
		})
	}
}

// La base caída no puede tirar la API ni contarle al cliente cómo se conecta.
func TestBaseCaida(t *testing.T) {
	bd, err := db.Abrir("postgres://app_api:secreta@127.0.0.1:1/grizz")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.Local(&clave.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := api.Nueva(bd, tokens)
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.FirmarLocal(clave, auth.Identidad{Sub: "x", Email: "x@ejemplo.com"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	resp := httptest.NewRecorder()
	v1.ServeHTTP(resp, r)

	var p struct{ Codigo, Detail string }
	if err := json.Unmarshal(resp.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if resp.Code != 500 || p.Codigo != "error_interno" {
		t.Errorf("respuesta %d %+v", resp.Code, p)
	}
}
