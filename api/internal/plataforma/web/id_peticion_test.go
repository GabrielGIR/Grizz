package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
)

func TestIDPeticion(t *testing.T) {
	var visto string // el ID que vio el handler de adentro
	h := IDPeticion(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visto = peticion.ID(r.Context())
		w.WriteHeader(http.StatusOK) // la respuesta sale: ya no se pueden sumar cabeceras
	}))
	atender := func() string {
		visto = ""
		resp := httptest.NewRecorder()
		h.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/", nil))
		if visto == "" {
			t.Fatal("el handler no recibió ningún ID en el contexto")
		}
		if got := resp.Result().Header.Get("X-Request-Id"); got != visto {
			t.Errorf("cabecera X-Request-Id = %q, se esperaba el mismo ID que vio el handler (%q)", got, visto)
		}
		return visto
	}

	if primero, segundo := atender(), atender(); primero == segundo {
		t.Errorf("dos requests recibieron el mismo ID: %q", primero)
	}
}
