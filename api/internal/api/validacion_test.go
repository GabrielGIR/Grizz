package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/web"
)

// El contrato real todavía no tiene ninguna ruta con cuerpo: se prueba con uno
// de mentira.
const contratoDePrueba = `
openapi: 3.0.3
info: { title: prueba, version: "1" }
paths:
  /v1/cosas:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [nombre, detalle]
              properties:
                nombre: { type: string, minLength: 1 }
                detalle:
                  type: object
                  properties:
                    precio: { type: string, pattern: '^\d+$' }
      responses: { "200": { description: ok } }
`

func TestValidarContrato(t *testing.T) {
	spec, err := openapi3.NewLoader().LoadFromData([]byte(contratoDePrueba))
	if err != nil {
		t.Fatal(err)
	}
	llego := false
	h := web.Encadenar(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { llego = true }),
		web.LimitarCuerpo, validarContrato(spec))

	casos := map[string]struct {
		cuerpo  string
		estado  int
		detalle string // tiene que aparecer en la respuesta
	}{
		"válido":              {`{"nombre":"x","detalle":{"precio":"10"}}`, 200, ""},
		"falta un campo":      {`{"nombre":"x"}`, 400, "detalle"},
		"tipo equivocado":     {`{"nombre":5,"detalle":{}}`, 400, "nombre: "},
		"error en lo anidado": {`{"nombre":"x","detalle":{"precio":"diez"}}`, 400, "detalle.precio: "},
		"JSON cortado":        {`{"nombre":`, 400, "no cumple el contrato"},
		"sin cuerpo":          {``, 400, "no cumple el contrato"},
		"más de 1 MB":         {`{"nombre":"` + strings.Repeat("a", 1<<20) + `"}`, 413, "demasiado grande"},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			llego = false
			r := httptest.NewRequest(http.MethodPost, "/v1/cosas", strings.NewReader(c.cuerpo))
			r.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			h.ServeHTTP(resp, r)

			if resp.Code != c.estado || llego != (c.estado == 200) {
				t.Fatalf("estado = %d (llegó al handler: %v), se esperaba %d: %s", resp.Code, llego, c.estado, resp.Body)
			}
			if c.estado == 200 {
				return
			}
			var p struct{ Detail string }
			if err := json.Unmarshal(resp.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(p.Detail, c.detalle) {
				t.Errorf("detail = %q, se esperaba que nombre %q", p.Detail, c.detalle)
			}
		})
	}
}
