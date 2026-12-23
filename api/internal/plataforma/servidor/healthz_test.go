package servidor

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Tarea de Gabriel, punto 1: estos tests fallan hasta que exista GET /healthz.

func TestTarea1HealthzResponde(t *testing.T) {
	// httptest simula un request sin abrir un puerto.
	resp := httptest.NewRecorder()
	rutas().ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if resp.Code != http.StatusOK {
		t.Errorf("GET /healthz: estado = %d, se esperaba 200", resp.Code)
	}
	if got := resp.Body.String(); got != "ok" {
		t.Errorf("GET /healthz: cuerpo = %q, se esperaba %q", got, "ok")
	}
}

func TestTarea1HealthzSoloAceptaGet(t *testing.T) {
	resp := httptest.NewRecorder()
	rutas().ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/healthz", nil))

	if resp.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz: estado = %d, se esperaba 405", resp.Code)
	}
}
