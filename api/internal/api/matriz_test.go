package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Desde qué rol se puede hacer algo: el que está más arriba también puede.
const (
	todos = iota
	gestion
	soloDueno
)

// operacion es una línea de la matriz de permisos (docs/requisitos/mvp.md, §2).
type operacion struct {
	cual string // método y ruta, como en el contrato
	rol  int
	bien int // qué responde si se puede
	// vencida: también anda con la cuenta en solo lectura (ADR-0023). Los GET, siempre.
	vencida bool
	// pro: no está en el plan Básico (ADR-0023).
	pro bool
	// pedir prepara lo que haga falta y arma el request. En nil, es la ruta sola.
	pedir func() (ruta string, cuerpo any)
	// despues deja el negocio como estaba, si hacerlo lo cambió para los que siguen.
	despues func()
}

// TestMatrizDePermisos recorre todos los endpoints con cada rol, sin token, desde
// otro negocio, con la cuenta vencida y en el plan Básico. Además controla que cada
// respuesta cumpla el contrato, y que a un encargado o a un empleado no le llegue
// ningún costo.
func TestMatrizDePermisos(t *testing.T) {
	l := abrirLocal(t)
	l.n.Contratar(t, "avanzado", 40) // la prueba no deja abrir tantas sucursales
	ajeno := l.base.CrearNegocio(t)
	ajeno.CrearSucursal(t, "Ajena")
	enLaAjena := l.como(ajeno.Dueno, l.n.ID)

	crear := func(ruta string, cuerpo any) objeto {
		t.Helper()
		estado, resp := l.dueno.mandar(t, "POST", ruta, cuerpo)
		if estado != 201 {
			t.Fatalf("preparar %s: %d %v", ruta, estado, resp)
		}
		return resp
	}
	hacer := func(ruta string) objeto { return l.dueno.espera(t, 200, "", "POST", ruta, nil) }
	cuantos := 0
	nombre := func() string { cuantos++; return fmt.Sprintf("Nuevo %d", cuantos) }
	etiqueta := func() (string, any) { return "", objeto{"nombre": nombre()} }
	cambiarEtiqueta := func(ruta string) func() (string, any) {
		return func() (string, any) {
			return ruta + "/" + crear(ruta, objeto{"nombre": nombre()})["id"].(string), objeto{"nombre": nombre()}
		}
	}
	producto := func() objeto {
		return objeto{"nombre": nombre(), "categoria_id": l.casco.CategoriaID, "unidad": "unidad", "atributos": []string{"Talle"},
			"variantes": []objeto{{"valores": []string{"S"}, "precio": "10"}}}
	}
	vender := func() objeto { return crear("/v1/ventas", venta(t, l.centro, "800", linea(l.m(), "1"))) }
	compra := func() objeto {
		return objeto{"id": dbtest.NuevoID(t), "sucursal_id": l.centro, "lineas": []objeto{linea(l.m(), "5", "costo_unitario", "300")}}
	}
	gastoCategoria := crear("/v1/gasto-categorias", objeto{"nombre": "Alquiler"})["id"]
	gasto := func() objeto {
		return objeto{"id": dbtest.NuevoID(t), "fecha": "2026-01-15", "categoria_id": gastoCategoria, "monto": "100.50"}
	}
	promocion := func() objeto {
		return objeto{"nombre": nombre(), "tipo": "porcentaje", "porcentaje": "10", "sucursal_id": l.centro,
			"producto_ids": []any{l.casco.ID}, "desde": "2026-01-01", "hasta": "2099-12-31"}
	}
	invitacion := func() objeto { return objeto{"rol": "empleado", "sucursal_id": l.centro} }
	sucursal := func() string { return crear("/v1/sucursales", objeto{"nombre": nombre()})["id"].(string) }
	// Lo que abre una sucursal la cierra: la prueba tiene un tope.
	archivarNuevas := func() {
		l.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE negocio_id = $1 AND nombre LIKE 'Nuevo%'`, l.n.ID)
	}
	motivo := objeto{"motivo": "Prueba"}
	mes := fmt.Sprintf("/v1/ventas?sucursal_id=%s", l.centro)

	operaciones := []operacion{
		{cual: "GET /v1/me", bien: 200},
		{cual: "GET /v1/me/permisos", bien: 200},
		{cual: "GET /v1/negocio", rol: soloDueno, bien: 200},
		{cual: "PATCH /v1/negocio", rol: soloDueno, bien: 200, pedir: func() (string, any) { return "", objeto{"nombre": nombre()} }},

		{cual: "GET /v1/sucursales", bien: 200},
		{cual: "POST /v1/sucursales", rol: soloDueno, bien: 201, pedir: etiqueta, despues: archivarNuevas},
		{cual: "PATCH /v1/sucursales/{id}", rol: soloDueno, bien: 200, despues: archivarNuevas,
			pedir: func() (string, any) { return "/v1/sucursales/" + sucursal(), objeto{"nombre": nombre()} }},
		{cual: "POST /v1/sucursales/{id}/archivar", rol: soloDueno, bien: 200, despues: archivarNuevas,
			pedir: func() (string, any) { return "/v1/sucursales/" + sucursal() + "/archivar", nil }},
		{cual: "POST /v1/sucursales/{id}/desarchivar", rol: soloDueno, bien: 200, despues: archivarNuevas,
			pedir: func() (string, any) {
				id := sucursal()
				hacer("/v1/sucursales/" + id + "/archivar")
				return "/v1/sucursales/" + id + "/desarchivar", nil
			}},

		{cual: "GET /v1/miembros", rol: soloDueno, bien: 200},
		{cual: "POST /v1/miembros/{id}/baja", rol: soloDueno, bien: 200, pedir: func() (string, any) {
			quien, _ := l.n.CrearMiembro(t, "empleado", l.norte)
			id := l.base.Valor(t, `SELECT id FROM membresias WHERE negocio_id = $1 AND usuario_id = $2`, l.n.ID, quien)
			return "/v1/miembros/" + id + "/baja", nil
		}},
		{cual: "GET /v1/invitaciones", rol: soloDueno, bien: 200},
		{cual: "POST /v1/invitaciones", rol: soloDueno, bien: 201, pedir: func() (string, any) { return "", invitacion() }},
		{cual: "POST /v1/invitaciones/{id}/revocar", rol: soloDueno, bien: 200, vencida: true, pedir: func() (string, any) {
			return "/v1/invitaciones/" + crear("/v1/invitaciones", invitacion())["invitacion"].(objeto)["id"].(string) + "/revocar", nil
		}},

		{cual: "POST /v1/plan/eleccion", rol: soloDueno, bien: 200, vencida: true,
			pedir: func() (string, any) { return "", objeto{"plan": "avanzado", "sucursales": 5} }},
		{cual: "POST /v1/plan/baja", rol: soloDueno, bien: 200, vencida: true, despues: func() { hacer("/v1/plan/baja/cancelar") }},
		{cual: "POST /v1/plan/baja/cancelar", rol: soloDueno, bien: 200, vencida: true,
			pedir: func() (string, any) { hacer("/v1/plan/baja"); return "", nil }},

		{cual: "GET /v1/categorias", bien: 200},
		{cual: "POST /v1/categorias", rol: gestion, bien: 201, pedir: etiqueta},
		{cual: "PATCH /v1/categorias/{id}", rol: gestion, bien: 200, pedir: cambiarEtiqueta("/v1/categorias")},
		{cual: "GET /v1/proveedores", rol: gestion, bien: 200},
		{cual: "POST /v1/proveedores", rol: gestion, bien: 201, pedir: etiqueta},
		{cual: "PATCH /v1/proveedores/{id}", rol: gestion, bien: 200, pedir: cambiarEtiqueta("/v1/proveedores")},
		{cual: "GET /v1/gasto-categorias", rol: soloDueno, bien: 200},
		{cual: "POST /v1/gasto-categorias", rol: soloDueno, bien: 201, pedir: etiqueta},
		{cual: "PATCH /v1/gasto-categorias/{id}", rol: soloDueno, bien: 200, pedir: cambiarEtiqueta("/v1/gasto-categorias")},

		{cual: "GET /v1/productos", bien: 200, pedir: func() (string, any) { return "/v1/productos?sucursal_id=" + l.centro.String(), nil }},
		{cual: "POST /v1/productos", rol: gestion, bien: 201, pedir: func() (string, any) { return "", producto() }},
		{cual: "GET /v1/productos/{id}", bien: 200, pedir: func() (string, any) { return "/v1/productos/" + l.casco.ID.String(), nil }},
		{cual: "PATCH /v1/productos/{id}", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/productos/" + l.casco.ID.String(), objeto{"descripcion": nombre()}
		}},
		{cual: "POST /v1/productos/{id}/variantes", rol: gestion, bien: 201, pedir: func() (string, any) {
			return "/v1/productos/" + l.casco.ID.String() + "/variantes", objeto{"valores": []string{nombre()}, "precio": "10"}
		}},
		{cual: "PATCH /v1/variantes/{id}", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/variantes/" + l.s().String(), objeto{"sku": nombre()}
		}},
		{cual: "PUT /v1/variantes/{id}/minimo", rol: gestion, bien: 200, pro: true, pedir: func() (string, any) {
			return "/v1/variantes/" + l.s().String() + "/minimo", objeto{"sucursal_id": l.centro, "minimo": "3"}
		}},
		{cual: "GET /v1/variantes", bien: 200, pedir: func() (string, any) { return "/v1/variantes?sucursal_id=" + l.centro.String(), nil }},

		{cual: "PUT /v1/precios", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "", objeto{"precios": []objeto{{"sucursal_id": l.centro, "variante_id": l.s(), "precio": "1000"}}}
		}},
		{cual: "POST /v1/precios/aumento", rol: gestion, bien: 200, pro: true, pedir: func() (string, any) {
			return "", objeto{"porcentaje": "10", "sucursal_id": l.centro}
		}},
		{cual: "POST /v1/precios/sugeridos", rol: soloDueno, bien: 200, pro: true, pedir: func() (string, any) {
			return "", objeto{"margen": "40", "sucursal_id": l.centro}
		}},
		{cual: "GET /v1/promociones", bien: 200},
		{cual: "POST /v1/promociones", rol: gestion, bien: 201, pedir: func() (string, any) { return "", promocion() }},
		{cual: "PATCH /v1/promociones/{id}", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/promociones/" + crear("/v1/promociones", promocion())["id"].(string), objeto{"activa": false}
		}},

		{cual: "GET /v1/stock", bien: 200, pedir: func() (string, any) { return "/v1/stock?sucursal_id=" + l.centro.String(), nil }},
		{cual: "GET /v1/stock/movimientos", rol: gestion, bien: 200, pedir: func() (string, any) {
			return fmt.Sprintf("/v1/stock/movimientos?sucursal_id=%s&variante_id=%s", l.centro, l.m()), nil
		}},
		{cual: "GET /v1/compras", rol: gestion, bien: 200},
		{cual: "POST /v1/compras", rol: gestion, bien: 201, pedir: func() (string, any) { return "", compra() }},
		{cual: "GET /v1/compras/{id}", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/compras/" + crear("/v1/compras", compra())["id"].(string), nil
		}},
		{cual: "POST /v1/compras/{id}/anular", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/compras/" + crear("/v1/compras", compra())["id"].(string) + "/anular", motivo
		}},
		{cual: "GET /v1/ajustes", rol: gestion, bien: 200},
		{cual: "POST /v1/ajustes", rol: gestion, bien: 201, pedir: func() (string, any) {
			return "", objeto{"id": dbtest.NuevoID(t), "sucursal_id": l.centro, "variante_id": l.m(), "cantidad": "1", "motivo": "conteo"}
		}},
		{cual: "GET /v1/transferencias", rol: gestion, bien: 200},
		{cual: "POST /v1/transferencias", rol: gestion, bien: 201, pedir: func() (string, any) {
			return "", objeto{"id": dbtest.NuevoID(t), "origen_id": l.centro, "destino_id": l.norte, "lineas": []objeto{linea(l.m(), "1")}}
		}},
		{cual: "POST /v1/importaciones", rol: soloDueno, bien: 200, pedir: func() (string, any) {
			return "", objeto{"id": dbtest.NuevoID(t), "sucursal_id": l.centro, "confirmar": false,
				"csv": "producto,categoria,precio,costo,cantidad\n" + nombre() + ",Cascos,100,50,1\n"}
		}},

		{cual: "POST /v1/ventas/vista-previa", bien: 200, pedir: func() (string, any) {
			return "", objeto{"sucursal_id": l.centro, "lineas": []objeto{linea(l.m(), "1")}, "pagos": []objeto{}}
		}},
		{cual: "GET /v1/ventas", bien: 200, pedir: func() (string, any) { return mes, nil }},
		{cual: "POST /v1/ventas", bien: 201, pedir: func() (string, any) { return "", venta(t, l.centro, "800", linea(l.m(), "1")) }},
		{cual: "GET /v1/ventas/{id}", bien: 200, pedir: func() (string, any) { return "/v1/ventas/" + vender()["id"].(string), nil }},
		{cual: "POST /v1/ventas/{id}/anular", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/ventas/" + vender()["id"].(string) + "/anular", motivo
		}},
		{cual: "POST /v1/ventas/{id}/devoluciones", rol: gestion, bien: 201, pedir: func() (string, any) {
			v := vender()
			vendida := v["lineas"].([]any)[0].(objeto)["id"]
			return "/v1/ventas/" + v["id"].(string) + "/devoluciones",
				objeto{"id": dbtest.NuevoID(t), "medio_reintegro": "efectivo", "lineas": []objeto{{"venta_linea_id": vendida, "cantidad": "1"}}}
		}},

		{cual: "GET /v1/gastos", rol: soloDueno, bien: 200, pedir: func() (string, any) { return "/v1/gastos?mes=2026-01", nil }},
		{cual: "POST /v1/gastos", rol: soloDueno, bien: 201, pedir: func() (string, any) { return "", gasto() }},
		{cual: "POST /v1/gastos/{id}/anular", rol: soloDueno, bien: 200, pedir: func() (string, any) {
			return "/v1/gastos/" + crear("/v1/gastos", gasto())["id"].(string) + "/anular", motivo
		}},
		{cual: "GET /v1/dashboard", rol: soloDueno, bien: 200},
		{cual: "GET /v1/reportes/dia", rol: gestion, bien: 200, pedir: func() (string, any) {
			return "/v1/reportes/dia?fecha=2026-01-15&sucursal_id=" + l.centro.String(), nil
		}},
		{cual: "GET /v1/reportes/excel", rol: soloDueno, bien: 200, pro: true},
		{cual: "GET /v1/exportacion", rol: soloDueno, bien: 200},
	}

	// Lo que no es sobre un negocio en el que ya se está: no tiene roles.
	sinRoles := []string{"POST /v1/negocios", "POST /v1/invitaciones/aceptar"}

	c := leerContrato(t)
	t.Run("están todos", func(t *testing.T) {
		probados := slices.Clone(sinRoles)
		for _, o := range operaciones {
			probados = append(probados, o.cual)
		}
		for _, cual := range c.operaciones {
			if !slices.Contains(probados, cual) {
				t.Errorf("%s no está en la matriz: decidí quién puede y agregalo", cual)
			}
		}
		if len(probados) != len(c.operaciones) {
			t.Errorf("la matriz tiene %d endpoints y el contrato %d", len(probados), len(c.operaciones))
		}
	})

	// armar completa la ruta y separa el método.
	armar := func(o operacion) (metodo, ruta string, cuerpo any) {
		metodo, ruta, _ = strings.Cut(o.cual, " ")
		if o.pedir != nil {
			propia, c := o.pedir()
			if propia != "" {
				ruta = propia
			}
			cuerpo = c
		}
		return metodo, ruta, cuerpo
	}
	// probar hace el request, compara el estado y revisa la respuesta contra el contrato.
	probar := func(t *testing.T, quien string, s sesion, estado int, metodo, ruta string, cuerpo any) *httptest.ResponseRecorder {
		t.Helper()
		resp := s.responder(t, metodo, ruta, cuerpo)
		if resp.Code != estado {
			t.Errorf("%s: %d %s, se esperaba %d", quien, resp.Code, resumido(resp), estado)
		}
		c.cumple(t, quien, metodo, ruta, resp)
		return resp
	}

	roles := []struct {
		nombre string
		s      sesion
	}{{"empleado", l.empleado}, {"encargado", l.encargado}, {"dueño", l.dueno}}
	for _, o := range operaciones {
		t.Run(o.cual, func(t *testing.T) {
			metodo, ruta, cuerpo := armar(o)
			probar(t, "sin token", l.como(auth.Identidad{}, l.n.ID), 401, metodo, ruta, cuerpo)
			if o.cual != "GET /v1/me" {
				probar(t, "el dueño de otro negocio", enLaAjena, 403, metodo, ruta, cuerpo)
			}
			for rol, r := range roles {
				if rol < o.rol {
					probar(t, r.nombre, r.s, 403, metodo, ruta, cuerpo)
					continue
				}
				resp := probar(t, r.nombre, r.s, o.bien, metodo, ruta, cuerpo)
				if rol < soloDueno && resp.Code < 300 {
					sinCostos(t, r.nombre, o.cual, resp)
				}
				if o.despues != nil {
					o.despues()
				}
				if rol < soloDueno {
					metodo, ruta, cuerpo = armar(o) // lo de recién ya está hecho: para el que sigue, otro
				}
			}
		})
	}

	// Los pedidos se arman antes: con la cuenta vencida no se puede preparar nada.
	type listo struct {
		operacion
		metodo, ruta string
		cuerpo       any
	}
	preparar := func(cuales func(operacion) bool) (listos []listo) {
		for _, o := range operaciones {
			if cuales(o) {
				metodo, ruta, cuerpo := armar(o)
				if o.cual == "POST /v1/plan/baja/cancelar" {
					hacer("/v1/plan/baja/cancelar")
				}
				listos = append(listos, listo{o, metodo, ruta, cuerpo})
				if strings.Contains(o.cual, "sucursales") && o.despues != nil {
					o.despues()
				}
			}
		}
		return listos
	}
	enBasico := preparar(func(o operacion) bool { return o.pro })
	enVencida := preparar(func(operacion) bool { return true })

	l.n.Contratar(t, "basico", 1)
	for _, o := range enBasico {
		probar(t, o.cual+" en Básico", l.dueno, 402, o.metodo, o.ruta, o.cuerpo)
	}
	l.n.Vencer(t, 3)
	for _, o := range enVencida {
		estado := 402
		if o.vencida || o.metodo == "GET" && !o.pro {
			estado = o.bien
		}
		probar(t, o.cual+" con la cuenta vencida", l.dueno, estado, o.metodo, o.ruta, o.cuerpo)
	}
}

// deContrato compara las respuestas con openapi.yaml. La API ya valida los pedidos;
// que ella misma cumpla lo que promete solo se controla acá.
type deContrato struct {
	rutas       routers.Router
	operaciones []string
}

func leerContrato(t *testing.T) deContrato {
	t.Helper()
	spec, err := contrato.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	spec.Servers = nil
	rutas, err := gorillamux.NewRouter(spec)
	if err != nil {
		t.Fatal(err)
	}
	c := deContrato{rutas: rutas}
	for ruta, item := range spec.Paths.Map() {
		for metodo := range item.Operations() {
			c.operaciones = append(c.operaciones, metodo+" "+ruta)
		}
	}
	slices.Sort(c.operaciones)
	return c
}

func (c deContrato) cumple(t *testing.T, quien, metodo, ruta string, resp *httptest.ResponseRecorder) {
	t.Helper()
	r := httptest.NewRequest(metodo, ruta, nil)
	encontrada, parametros, err := c.rutas.FindRoute(r)
	if err != nil {
		t.Fatalf("%s %s: %v", metodo, ruta, err)
	}
	err = openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: r, PathParams: parametros, Route: encontrada},
		Status:                 resp.Code,
		Header:                 resp.Header(),
		Body:                   io.NopCloser(bytes.NewReader(resp.Body.Bytes())),
	})
	if err != nil {
		t.Errorf("%s: %s %s responde %d, y no cumple el contrato: %v", quien, metodo, ruta, resp.Code, err)
	}
}

// sinCostos falla si la respuesta trae un costo o una ganancia. Un encargado ve
// solo el costo de la compra que cargó él (docs/requisitos/mvp.md, §2).
func sinCostos(t *testing.T, quien, cual string, resp *httptest.ResponseRecorder) {
	t.Helper()
	if cual == "POST /v1/compras" {
		return
	}
	var todo any
	if err := json.Unmarshal(resp.Body.Bytes(), &todo); err != nil {
		t.Fatal(err)
	}
	var mirar func(any)
	mirar = func(v any) {
		switch v := v.(type) {
		case objeto:
			for campo, valor := range v {
				if strings.Contains(campo, "costo") || strings.Contains(campo, "margen") || strings.Contains(campo, "ganancia") {
					t.Errorf("%s: a un %s le llega %s = %v", cual, quien, campo, valor)
				}
				mirar(valor)
			}
		case []any:
			for _, x := range v {
				mirar(x)
			}
		}
	}
	mirar(todo)
}

func resumido(resp *httptest.ResponseRecorder) string {
	return strings.ToValidUTF8(resp.Body.String()[:min(300, resp.Body.Len())], "")
}
