package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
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

// Dos cosas que el contrato deja pasar y la base no: tienen que ser un error del
// pedido, no una falla de Grizz.
func TestLoQueLaBaseNoAcepta(t *testing.T) {
	l := abrirLocal(t)
	l.dueno.espera(t, 400, "pedido_invalido", "PATCH", "/v1/negocio", objeto{"nombre": "Repuestos \u0000"})
	l.base.Ejecutar(t, `UPDATE stock SET cantidad = 999999999 WHERE sucursal_id = $1 AND variante_id = $2`, l.centro, l.s())
	l.dueno.espera(t, 422, "numero_muy_grande", "POST", "/v1/ajustes", objeto{
		"id": dbtest.NuevoID(t), "sucursal_id": l.centro, "variante_id": l.s(), "cantidad": "999999999", "motivo": "conteo"})
}

// Lo que se pega desde Word o una web trae a veces un espacio que no se corta: se
// ve vacío, pero no es un espacio común.
func TestUnTextoQueSeVeVacio(t *testing.T) {
	l := abrirLocal(t)
	const vacio = "\u00a0 \u2003"
	for _, c := range []struct {
		metodo, ruta string
		cuerpo       objeto
	}{
		{"POST", "/v1/categorias", objeto{"nombre": vacio}},
		{"POST", "/v1/proveedores", objeto{"nombre": vacio}},
		{"POST", "/v1/gasto-categorias", objeto{"nombre": vacio}},
		{"POST", "/v1/sucursales", objeto{"nombre": vacio}},
		{"PATCH", "/v1/productos/" + l.casco.ID.String(), objeto{"nombre": vacio}},
		{"PATCH", "/v1/productos/" + l.casco.ID.String(), objeto{"atributos": []string{vacio}}},
		{"POST", "/v1/promociones", objeto{"nombre": vacio, "tipo": "porcentaje", "porcentaje": "10"}},
		{"POST", "/v1/ventas/" + uuid.NewString() + "/anular", objeto{"motivo": vacio}},
	} {
		l.dueno.espera(t, 400, "pedido_invalido", c.metodo, c.ruta, c.cuerpo)
	}
	l.dueno.espera(t, 201, "", "POST", "/v1/categorias", objeto{"nombre": "¿?"})
}

// Lo que sale en detail lo lee una persona.
func TestLosErroresDelPedidoEnEspanol(t *testing.T) {
	l := abrirLocal(t)
	for _, c := range []struct {
		cuerpo  objeto
		detalle string
	}{
		{objeto{}, "nombre: falta completarlo"},
		{objeto{"nombre": ""}, "nombre: no puede quedar vacío"},
		{objeto{"nombre": "   "}, "nombre: no es un valor válido"},
		{objeto{"nombre": strings.Repeat("a", 121)}, "nombre: puede tener hasta 120 caracteres"},
		{objeto{"nombre": 5}, "nombre: no es un valor válido"},
	} {
		if r := l.dueno.espera(t, 400, "pedido_invalido", "POST", "/v1/categorias", c.cuerpo); r["detail"] != c.detalle {
			t.Errorf("%v: %q, se esperaba %q", c.cuerpo, r["detail"], c.detalle)
		}
	}
	r := l.dueno.espera(t, 400, "pedido_invalido", "POST", "/v1/ventas", con(venta(t, l.centro, "1"), "lineas", []objeto{}))
	if r["detail"] != "lineas: no puede quedar vacío" {
		t.Errorf("sin líneas: %q", r["detail"])
	}
}

// El JSON de Go no distingue mayúsculas en los nombres: si el pedido se leyera de
// nuevo después de validarlo, "ROL" pisaría a "rol" y se podría invitar a otro dueño
// (ADR-0024).
func TestUnCampoRepetidoNoEsquivaElContrato(t *testing.T) {
	l := abrirLocal(t)
	for _, campos := range []string{`"rol":"empleado","ROL":"dueno"`, `"ROL":"dueno","rol":"empleado"`, `"ROL":"dueno"`, `"rol":"dueno"`} {
		cuerpo := json.RawMessage(fmt.Sprintf(`{"sucursal_id":%q,%s}`, l.centro, campos))
		estado, resp := l.dueno.mandar(t, "POST", "/v1/invitaciones", cuerpo)
		if i, _ := resp["invitacion"].(objeto); estado != 400 && (estado != 201 || i["rol"] != "empleado") {
			t.Errorf("%s: %d %v", campos, estado, resp)
		}
	}
	if n := l.base.Valor(t, `SELECT count(*) FROM invitaciones WHERE rol NOT IN ('empleado', 'encargado')`); n != "0" {
		t.Errorf("quedaron %s invitaciones con otro rol", n)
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
