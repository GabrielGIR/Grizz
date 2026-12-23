package api_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

// Prueba el servidor completo, desde el request HTTP hasta la base.
func TestVerMiUsuario(t *testing.T) {
	s := montar(t)
	id, existente := s.base.CrearUsuario(t)
	mismoEmail := auth.Identidad{Sub: "google|" + id.String(), Email: existente.Email, Nombre: "Otra"}

	casos := []struct {
		nombre, metodo, ruta string
		quien                auth.Identidad
		estado               int
		codigo               string
	}{
		{"una persona conocida", "GET", "/v1/me", existente, 200, ""},
		{"sin token", "GET", "/v1/me", auth.Identidad{}, 401, "sin_sesion"},
		{"el email es de otra cuenta", "GET", "/v1/me", mismoEmail, 409, "email_en_uso"},
		{"una ruta que no existe", "GET", "/v1/nada", existente, 404, "ruta_inexistente"},
		{"un método que no existe", "DELETE", "/v1/me", existente, 405, "metodo_no_permitido"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			estado, cuerpo := s.como(c.quien, uuid.Nil).mandar(t, c.metodo, c.ruta, nil)
			codigo, _ := cuerpo["codigo"].(string)
			if estado != c.estado || codigo != c.codigo {
				t.Errorf("respuesta %d %v, se esperaba %d %q", estado, cuerpo, c.estado, c.codigo)
			}
		})
	}
}

func TestMisNegocios(t *testing.T) {
	s := montar(t)
	n := s.base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	_, empleado := n.CrearMiembro(t, "empleado", centro)
	_, afuera := s.base.CrearUsuario(t)

	membresias := func(quien auth.Identidad) []any {
		t.Helper()
		estado, yo := s.como(quien, uuid.Nil).mandar(t, "GET", "/v1/me", nil)
		if estado != 200 {
			t.Fatalf("GET /v1/me: %d %v", estado, yo)
		}
		return yo["membresias"].([]any)
	}
	if ms := membresias(n.Dueno); len(ms) != 1 || ms[0].(map[string]any)["rol"] != "dueno" || ms[0].(map[string]any)["sucursal_id"] != nil {
		t.Errorf("el dueño ve %v", ms)
	}
	if ms := membresias(empleado); len(ms) != 1 || ms[0].(map[string]any)["sucursal_id"] != centro.String() {
		t.Errorf("el empleado ve %v", ms)
	}
	if ms := membresias(afuera); len(ms) != 0 {
		t.Errorf("alguien sin negocio ve %v", ms)
	}
}

// La base caída no puede tirar la API ni contarle al cliente cómo se conecta.
func TestBaseCaida(t *testing.T) {
	s := montarCon(t, nil, "postgres://app_api:secreta@127.0.0.1:1/grizz")
	estado, cuerpo := s.como(auth.Identidad{Sub: "x", Email: "x@ejemplo.com"}, uuid.Nil).mandar(t, "GET", "/v1/me", nil)
	if estado != 500 || cuerpo["codigo"] != "error_interno" {
		t.Errorf("respuesta %d %v", estado, cuerpo)
	}
}
