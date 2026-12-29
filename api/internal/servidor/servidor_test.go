package servidor

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthz(t *testing.T) {
	casos := map[string]int{
		http.MethodGet:  http.StatusOK,
		http.MethodPost: http.StatusMethodNotAllowed,
	}
	for metodo, esperado := range casos {
		t.Run(metodo, func(t *testing.T) {
			w := httptest.NewRecorder()
			Nuevo().ServeHTTP(w, httptest.NewRequest(metodo, "/healthz", nil))
			if w.Code != esperado {
				t.Errorf("%s /healthz: dio %d, esperaba %d", metodo, w.Code, esperado)
			}
		})
	}
}
