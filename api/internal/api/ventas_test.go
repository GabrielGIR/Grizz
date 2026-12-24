package api_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// objeto es un JSON, para escribir los pedidos cortos.
type objeto = map[string]any

// local es un negocio listo para vender: dos sucursales, un casco en dos talles
// a $1.000 y $800, y una cubierta a $500 sin precio en Norte.
type local struct {
	servidorPrueba
	n              dbtest.Negocio
	centro, norte  uuid.UUID
	casco          dbtest.Producto // talles S y M
	cubierta       dbtest.Producto
	dueno          sesion
	encargado      sesion // de Centro
	empleado       sesion // de Centro
	empleadoNorte  sesion
	encargadoNorte sesion
}

func abrirLocal(t *testing.T) local {
	t.Helper()
	s := montar(t)
	n := s.base.CrearNegocio(t)
	l := local{servidorPrueba: s, n: n, centro: n.CrearSucursal(t, "Centro"), norte: n.CrearSucursal(t, "Norte")}
	l.casco = n.CrearProducto(t, "Casco integral", "S", "M")
	l.cubierta = n.CrearProducto(t, "Cubierta")
	for _, sucursal := range []uuid.UUID{l.centro, l.norte} {
		n.PonerPrecio(t, sucursal, l.casco.Variantes[0], "1000")
		n.PonerPrecio(t, sucursal, l.casco.Variantes[1], "800")
		n.CargarStock(t, sucursal, l.casco.Variantes[0], "10", "400")
		n.CargarStock(t, sucursal, l.casco.Variantes[1], "10", "300")
	}
	n.PonerPrecio(t, l.centro, l.cubierta.Variantes[0], "500")
	n.CargarStock(t, l.centro, l.cubierta.Variantes[0], "10", "200")

	miembro := func(rol string, sucursal uuid.UUID) sesion {
		_, quien := n.CrearMiembro(t, rol, sucursal)
		return s.como(quien, n.ID)
	}
	l.dueno = s.como(n.Dueno, n.ID)
	l.encargado, l.empleado = miembro("encargado", l.centro), miembro("empleado", l.centro)
	l.encargadoNorte, l.empleadoNorte = miembro("encargado", l.norte), miembro("empleado", l.norte)
	return l
}

func (l local) s() uuid.UUID     { return l.casco.Variantes[0] }
func (l local) m() uuid.UUID     { return l.casco.Variantes[1] }
func (l local) rueda() uuid.UUID { return l.cubierta.Variantes[0] }

func linea(variante uuid.UUID, cantidad string, extra ...any) objeto {
	o := objeto{"variante_id": variante, "cantidad": cantidad}
	for i := 0; i < len(extra); i += 2 {
		o[extra[i].(string)] = extra[i+1]
	}
	return o
}

func pago(medio, monto string) objeto { return objeto{"medio": medio, "monto": monto} }

// venta arma un pedido pagado en efectivo.
func venta(t *testing.T, sucursal uuid.UUID, total string, lineas ...objeto) objeto {
	return objeto{
		"id": dbtest.NuevoID(t), "sucursal_id": sucursal, "lineas": lineas,
		"pagos": []objeto{pago("efectivo", total)}, "total": total,
	}
}

func con(o objeto, campos ...any) objeto {
	nuevo := objeto{}
	for k, v := range o {
		nuevo[k] = v
	}
	for i := 0; i < len(campos); i += 2 {
		nuevo[campos[i].(string)] = campos[i+1]
	}
	return nuevo
}

// espera hace un request y falla si no responde ese estado (y ese código, si no
// es ""). Devuelve la respuesta.
func (s sesion) espera(t *testing.T, estado int, codigo, metodo, ruta string, cuerpo any) objeto {
	t.Helper()
	got, resp := s.mandar(t, metodo, ruta, cuerpo)
	if c, _ := resp["codigo"].(string); got != estado || c != codigo {
		t.Fatalf("%s %s: %d %v, se esperaba %d %q", metodo, ruta, got, resp, estado, codigo)
	}
	return resp
}

func (s sesion) promocion(t *testing.T, campos objeto) string {
	t.Helper()
	p := con(objeto{"nombre": "Promo", "desde": "2026-01-01", "hasta": "2099-12-31"})
	for k, v := range campos {
		p[k] = v
	}
	return s.espera(t, 201, "", "POST", "/v1/promociones", p)["id"].(string)
}

func TestVender(t *testing.T) {
	l := abrirLocal(t)
	pedido := venta(t, l.centro, "3800", linea(l.s(), "3"), linea(l.m(), "1"))
	pedido["pagos"] = []objeto{pago("efectivo", "800"), pago("debito", "2500"), pago("efectivo", "500")}

	v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", pedido)
	if v["numero"] != "0001-00000001" || v["total"] != "3800" || v["se_puede_anular"] != true {
		t.Errorf("venta = %v", v)
	}
	if ls := v["lineas"].([]any); ls[0].(objeto)["descripcion"] != "Casco integral · S" {
		t.Errorf("líneas = %v", ls)
	}
	// Dos pagos en efectivo son uno solo de $1.300.
	if ps := fmt.Sprint(v["pagos"]); ps != "[map[medio:debito monto:2500] map[medio:efectivo monto:1300]]" {
		t.Errorf("pagos = %s", ps)
	}
	if got := l.n.Stock(t, l.centro, l.s()); got != "7.000 a 400.0000" {
		t.Errorf("stock del S = %s", got)
	}

	// Repetirla devuelve la misma, sin gastar otro número ni otro stock.
	otra := l.empleado.espera(t, 200, "", "POST", "/v1/ventas", pedido)
	if otra["numero"] != v["numero"] || l.n.Stock(t, l.centro, l.s()) != "7.000 a 400.0000" {
		t.Errorf("la repetida = %v", otra)
	}
	l.empleado.espera(t, 422, "id_con_otro_contenido", "POST", "/v1/ventas", con(pedido, "total", "1"))

	siguiente := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "500", linea(l.rueda(), "1")))
	if siguiente["numero"] != "0001-00000002" {
		t.Errorf("la que sigue tiene el número %v", siguiente["numero"])
	}
	norte := l.dueno.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.norte, "800", linea(l.m(), "1")))
	if norte["numero"] != "0002-00000001" {
		t.Errorf("la de Norte tiene el número %v", norte["numero"])
	}
	l.n.RevisarStock(t)
}

func TestVentaRechazada(t *testing.T) {
	l := abrirLocal(t)
	otro := abrirLocal(t)
	dosPorUno := l.dueno.promocion(t, objeto{"tipo": "cantidad", "lleva": 2, "paga": 1, "combina_variantes": true, "gratis": "menor_precio",
		"producto_ids": []uuid.UUID{l.casco.ID}})
	enEfectivo := l.dueno.promocion(t, objeto{"tipo": "medio_pago", "porcentaje": "10", "medio_pago": "efectivo"})
	archivado := l.n.CrearProducto(t, "Discontinuado")
	l.n.PonerPrecio(t, l.centro, archivado.Variantes[0], "100")
	l.base.Ejecutar(t, `UPDATE productos SET archivado_en = now() WHERE id = $1`, archivado.ID)
	sinPrecio := l.n.CrearProducto(t, "Sin precio")
	v4 := uuid.New()

	casos := []struct {
		nombre string
		quien  sesion
		pedido objeto
		estado int
		codigo string
	}{
		{"sin stock", l.empleado, venta(t, l.centro, "11000", linea(l.s(), "11")), 409, "sin_stock"},
		{"sin stock sumando dos líneas", l.empleado, venta(t, l.centro, "11000", linea(l.s(), "6"), linea(l.s(), "5")), 409, "sin_stock"},
		{"precio manual de un empleado", l.empleado, venta(t, l.centro, "900", linea(l.s(), "1", "precio_manual", "900")), 403, "rol_no_permitido"},
		{"precio manual y promoción", l.encargado, venta(t, l.centro, "900", linea(l.s(), "2", "precio_manual", "900", "promocion_id", dosPorUno)), 422, "dos_descuentos"},
		{"un 2x1 con una unidad", l.empleado, venta(t, l.centro, "1000", linea(l.s(), "1", "promocion_id", dosPorUno)), 422, "promocion_no_alcanza"},
		{"una promoción de otro producto", l.empleado, venta(t, l.centro, "500", linea(l.rueda(), "2", "promocion_id", dosPorUno)), 422, "promocion_no_corresponde"},
		{"una promoción de línea como si fuera de medio de pago", l.empleado, con(venta(t, l.centro, "1000", linea(l.s(), "1")), "promocion_medio_id", dosPorUno), 422, "promocion_no_corresponde"},
		{"descuento por efectivo pagando con dos medios", l.empleado, con(venta(t, l.centro, "900", linea(l.s(), "1")), "promocion_medio_id", enEfectivo,
			"pagos", []objeto{pago("efectivo", "500"), pago("debito", "400")}), 422, "promocion_no_corresponde"},
		{"cambió el precio", l.empleado, venta(t, l.centro, "900", linea(l.s(), "1")), 409, "total_cambio"},
		{"los pagos no suman", l.empleado, con(venta(t, l.centro, "1000", linea(l.s(), "1")), "pagos", []objeto{pago("efectivo", "999")}), 422, "pagos_no_suman"},
		{"media unidad", l.empleado, venta(t, l.centro, "500", linea(l.s(), "0.5")), 422, "cantidad_invalida"},
		{"cero unidades", l.empleado, venta(t, l.centro, "0", linea(l.s(), "0")), 422, "cantidad_invalida"},
		{"un producto archivado", l.empleado, venta(t, l.centro, "100", linea(archivado.Variantes[0], "1")), 409, "articulo_archivado"},
		{"un producto sin precio", l.empleado, venta(t, l.centro, "100", linea(sinPrecio.Variantes[0], "1")), 409, "sin_precio"},
		{"un producto de otro negocio", l.dueno, venta(t, l.centro, "1000", linea(otro.s(), "1")), 404, "no_existe"},
		{"una sucursal de otro negocio", l.dueno, venta(t, otro.centro, "1000", linea(l.s(), "1")), 404, "no_existe"},
		{"en otra sucursal", l.empleadoNorte, venta(t, l.centro, "1000", linea(l.s(), "1")), 403, "otra_sucursal"},
		{"en otro negocio", otro.como(otro.n.Dueno, l.n.ID), venta(t, l.centro, "1000", linea(l.s(), "1")), 403, "sin_acceso"},
		{"un ID que no es v7", l.empleado, con(venta(t, l.centro, "1000", linea(l.s(), "1")), "id", v4), 422, "id_invalido"},
		{"un monto negativo no cumple el contrato", l.empleado, venta(t, l.centro, "-1000", linea(l.s(), "1")), 400, "pedido_invalido"},
		{"sin líneas no cumple el contrato", l.empleado, con(venta(t, l.centro, "0"), "lineas", []objeto{}), 400, "pedido_invalido"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			c.quien.espera(t, c.estado, c.codigo, "POST", "/v1/ventas", c.pedido)
		})
	}

	// Nada de eso dejó rastro, ni siquiera un número salteado.
	if got := l.base.Valor(t, `SELECT count(*) FROM ventas WHERE negocio_id = $1`, l.n.ID); got != "0" {
		t.Errorf("quedaron %s ventas", got)
	}
	v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "1000", linea(l.s(), "1")))
	if v["numero"] != "0001-00000001" {
		t.Errorf("la primera venta tiene el número %v", v["numero"])
	}
	l.n.RevisarStock(t)

	l.n.Vencer(t, 1)
	l.dueno.espera(t, 402, "solo_lectura", "POST", "/v1/ventas", venta(t, l.centro, "1000", linea(l.s(), "1")))
	l.dueno.espera(t, 200, "", "GET", "/v1/ventas", nil)
}

func TestVentaConDescuentos(t *testing.T) {
	l := abrirLocal(t)
	porciento := l.dueno.promocion(t, objeto{"tipo": "porcentaje", "porcentaje": "20", "categoria_ids": []uuid.UUID{l.cubierta.CategoriaID}})
	efectivo := l.dueno.promocion(t, objeto{"tipo": "medio_pago", "porcentaje": "10", "medio_pago": "efectivo"})

	// El manual y la de 20% no llevan el 10%: un solo descuento por línea (RN-14).
	pedido := con(venta(t, l.centro, "2050",
		linea(l.s(), "1", "precio_manual", "750"),
		linea(l.rueda(), "1", "promocion_id", porciento),
		linea(l.s(), "1")), "promocion_medio_id", efectivo)
	v := l.encargado.espera(t, 201, "", "POST", "/v1/ventas", pedido)
	if v["subtotal"] != "2150" || v["descuento_medio_pago"] != "100" || v["promocion_medio"] != "Promo" {
		t.Errorf("venta = %v", v)
	}
	var totales []string
	for _, li := range v["lineas"].([]any) {
		if li.(objeto)["costo_unitario"] != nil {
			t.Error("el encargado ve un costo")
		}
		totales = append(totales, li.(objeto)["total"].(string))
	}
	if fmt.Sprint(totales) != "[750 400 900]" {
		t.Errorf("totales = %v", totales)
	}

	// Cambiar el precio o archivar la promoción no cambia una venta hecha.
	l.n.PonerPrecio(t, l.centro, l.s(), "5000")
	l.dueno.espera(t, 200, "", "PATCH", "/v1/promociones/"+porciento, objeto{"archivada": true})
	vista := l.dueno.espera(t, 200, "", "GET", "/v1/ventas/"+v["id"].(string), nil)
	if vista["total"] != "2050" || vista["lineas"].([]any)[2].(objeto)["costo_unitario"] != "400" {
		t.Errorf("la venta cambió: %v", vista)
	}
	l.encargado.espera(t, 422, "promocion_no_corresponde", "POST", "/v1/ventas", venta(t, l.centro, "400", linea(l.rueda(), "1", "promocion_id", porciento)))
}

// Todo bonificado: total cero, y ningún pago que guardar.
func TestVentaEnCero(t *testing.T) {
	l := abrirLocal(t)
	v := l.encargado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "0", linea(l.s(), "1", "precio_manual", "0")))
	if len(v["pagos"].([]any)) != 0 {
		t.Errorf("pagos = %v", v["pagos"])
	}
}

// Por peso, el importe redondeado dividido la cantidad no da el precio de lista.
// Sin descuento tiene que decir ese, o el comprobante mostraría una rebaja (o un
// recargo) que no existe.
func TestElPrecioPorPesoEsElDeLista(t *testing.T) {
	l := abrirLocal(t)
	l.base.Ejecutar(t, `UPDATE productos SET unidad = 'kg' WHERE id = $1`, l.casco.ID)
	l.n.PonerPrecio(t, l.centro, l.s(), "100.55")
	v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "12.57", linea(l.s(), "0.125")))
	if got := v["lineas"].([]any)[0].(objeto); got["precio_cobrado"] != "100.55" || got["importe"] != "12.57" {
		t.Errorf("la línea = %v", got)
	}
}

func TestVistaPrevia(t *testing.T) {
	l := abrirLocal(t)
	dosPorUno := l.dueno.promocion(t, objeto{"tipo": "cantidad", "lleva": 2, "paga": 1, "combina_variantes": true, "gratis": "menor_precio",
		"producto_ids": []uuid.UUID{l.casco.ID}})
	efectivo := l.dueno.promocion(t, objeto{"tipo": "medio_pago", "porcentaje": "10", "medio_pago": "efectivo"})
	ver := func(lineas []objeto, extra ...any) objeto {
		t.Helper()
		return l.empleado.espera(t, 200, "", "POST", "/v1/ventas/vista-previa",
			con(objeto{"sucursal_id": l.centro, "lineas": lineas, "pagos": []objeto{}}, extra...))
	}

	vacia := ver([]objeto{})
	if vacia["total"] != "0" || len(vacia["lineas"].([]any)) != 0 || len(vacia["promociones_medio"].([]any)) != 1 {
		t.Errorf("vacía = %v", vacia)
	}

	incompleta := ver([]objeto{linea(l.s(), "1", "promocion_id", dosPorUno), linea(l.rueda(), "11")}, "promocion_medio_id", efectivo)
	casco, rueda := incompleta["lineas"].([]any)[0].(objeto), incompleta["lineas"].([]any)[1].(objeto)
	if casco["promocion_incompleta"] != true || casco["total"] != "1000" || casco["promocion_id"] != dosPorUno {
		t.Errorf("el 2x1 incompleto = %v", casco)
	}
	if rueda["alcanza"] != false || rueda["stock"] != "10" || rueda["total"] != "4950" || len(rueda["promociones"].([]any)) != 0 {
		t.Errorf("la que no alcanza = %v", rueda)
	}
	if incompleta["promocion_medio_aplica"] != true || incompleta["falta"] != "5950" {
		t.Errorf("sin pagos todavía = %v", incompleta)
	}

	completa := ver([]objeto{linea(l.s(), "1", "promocion_id", dosPorUno), linea(l.m(), "1", "promocion_id", dosPorUno)},
		"promocion_medio_id", efectivo, "pagos", []objeto{pago("debito", "1200")})
	if completa["total"] != "1000" || completa["falta"] != "-200" || completa["promocion_medio_aplica"] != false {
		t.Errorf("completa = %v", completa)
	}
	if got := l.n.Stock(t, l.centro, l.s()); got != "10.000 a 400.0000" {
		t.Errorf("la vista previa movió stock: %s", got)
	}
}

// Lo que muestra la vista previa es lo que se registra: mismo total, línea por línea.
func TestVistaPreviaIgualALaVenta(t *testing.T) {
	l := abrirLocal(t)
	efectivo := l.dueno.promocion(t, objeto{"tipo": "medio_pago", "porcentaje": "7.5", "medio_pago": "efectivo"})
	l.n.PonerPrecio(t, l.centro, l.s(), "999.99")
	l.n.PonerPrecio(t, l.centro, l.m(), "333.33")
	lineas := []objeto{linea(l.s(), "1"), linea(l.m(), "3"), linea(l.rueda(), "7")}

	previa := l.empleado.espera(t, 200, "", "POST", "/v1/ventas/vista-previa", objeto{
		"sucursal_id": l.centro, "lineas": lineas, "pagos": []objeto{}, "promocion_medio_id": efectivo})
	hecha := l.empleado.espera(t, 201, "", "POST", "/v1/ventas",
		con(venta(t, l.centro, previa["total"].(string), lineas...), "promocion_medio_id", efectivo))
	for i := range lineas {
		a, b := previa["lineas"].([]any)[i].(objeto), hecha["lineas"].([]any)[i].(objeto)
		if a["total"] != b["total"] || a["precio_cobrado"] != b["precio_cobrado"] {
			t.Errorf("línea %d: %v y %v", i, a, b)
		}
	}
}

// Diez ventas a la vez de un producto con stock 10, tres por venta: entran tres.
func TestVentasALaVez(t *testing.T) {
	l := abrirLocal(t)
	var espera sync.WaitGroup
	estados := make(chan int, 10)
	for range 10 {
		pedido := venta(t, l.centro, "5400", linea(l.s(), "3"), linea(l.m(), "3"))
		espera.Go(func() {
			estado, _ := l.empleado.mandar(t, "POST", "/v1/ventas", pedido)
			estados <- estado
		})
	}
	espera.Wait()
	close(estados)
	cuenta := map[int]int{}
	for e := range estados {
		cuenta[e]++
	}
	if cuenta[201] != 3 || cuenta[409] != 7 {
		t.Errorf("respuestas = %v", cuenta)
	}
	if got := l.base.Valor(t, `SELECT string_agg(numero::text, ',' ORDER BY numero) FROM ventas WHERE negocio_id = $1`, l.n.ID); got != "1,2,3" {
		t.Errorf("números = %s", got)
	}
	l.n.RevisarStock(t)
}

// Anular a la vez ventas con los mismos productos cargados al revés. Si el stock
// no se bloqueara siempre en el mismo orden, dos anulaciones podrían quedar
// esperándose una a la otra, y Postgres cortaría una con un error.
func TestAnularALaVez(t *testing.T) {
	l := abrirLocal(t)
	for range 4 { // el cruce no se da siempre: se prueba varias veces
		var rutas []string
		for i := range 8 {
			lineas := []objeto{linea(l.s(), "1"), linea(l.m(), "1")}
			if i%2 == 0 {
				lineas[0], lineas[1] = lineas[1], lineas[0]
			}
			v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "1800", lineas...))
			rutas = append(rutas, "/v1/ventas/"+v["id"].(string)+"/anular")
		}
		var espera sync.WaitGroup
		for _, ruta := range rutas {
			espera.Go(func() {
				if estado, resp := l.dueno.mandar(t, "POST", ruta, objeto{"motivo": "Prueba"}); estado != 200 {
					t.Errorf("anular: %d %v", estado, resp)
				}
			})
		}
		espera.Wait()
	}
	if s, m := l.n.Stock(t, l.centro, l.s()), l.n.Stock(t, l.centro, l.m()); s != "10.000 a 400.0000" || m != "10.000 a 300.0000" {
		t.Errorf("stock = %s y %s", s, m)
	}
	l.n.RevisarStock(t)
}

// El mismo pedido cinco veces a la vez (alguien toca Cobrar muchas veces).
func TestLaMismaVentaALaVez(t *testing.T) {
	l := abrirLocal(t)
	pedido := venta(t, l.centro, "1000", linea(l.s(), "1"))
	var espera sync.WaitGroup
	numeros := make(chan any, 5)
	for range 5 {
		espera.Go(func() {
			_, v := l.empleado.mandar(t, "POST", "/v1/ventas", pedido)
			numeros <- v["numero"]
		})
	}
	espera.Wait()
	close(numeros)
	for n := range numeros {
		if n != "0001-00000001" {
			t.Errorf("número = %v", n)
		}
	}
	if got := l.n.Stock(t, l.centro, l.s()); got != "9.000 a 400.0000" {
		t.Errorf("stock = %s", got)
	}
	if got := l.base.Valor(t, `SELECT ultimo FROM contadores WHERE sucursal_id = $1 AND tipo = 'venta'`, l.centro); got != "1" {
		t.Errorf("se gastaron %s números", got)
	}
}

func TestAnularVenta(t *testing.T) {
	l := abrirLocal(t)
	v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "2800", linea(l.s(), "2"), linea(l.m(), "1")))
	ruta := "/v1/ventas/" + v["id"].(string) + "/anular"
	motivo := objeto{"motivo": "Se equivocó de talle"}

	l.empleado.espera(t, 403, "rol_no_permitido", "POST", ruta, motivo)
	l.encargadoNorte.espera(t, 403, "otra_sucursal", "POST", ruta, motivo)
	l.encargado.espera(t, 400, "pedido_invalido", "POST", ruta, objeto{"motivo": "  "})

	// Entre medio se compró más caro: la mercadería vuelve al costo con el que salió.
	l.base.Ejecutar(t, `UPDATE stock SET costo_promedio = 900 WHERE sucursal_id = $1 AND variante_id = $2`, l.centro, l.s())
	anulada := l.encargado.espera(t, 200, "", "POST", ruta, motivo)
	if anulada["anulado_en"] == nil || anulada["motivo_anulacion"] != "Se equivocó de talle" || anulada["se_puede_anular"] != false {
		t.Errorf("anulada = %v", anulada)
	}
	if got := l.n.Stock(t, l.centro, l.s()); got != "10.000 a 800.0000" { // (8 × 900 + 2 × 400) / 10
		t.Errorf("stock = %s", got)
	}
	otra := l.dueno.espera(t, 200, "", "POST", ruta, objeto{"motivo": "Otra vez"})
	if otra["motivo_anulacion"] != "Se equivocó de talle" || l.n.Stock(t, l.centro, l.s()) != "10.000 a 800.0000" {
		t.Errorf("anularla dos veces cambió algo: %v", otra)
	}
	l.dueno.espera(t, 404, "no_existe", "POST", "/v1/ventas/"+uuid.NewString()+"/anular", motivo)
	l.n.RevisarStock(t)

	// Una del mes pasado ya no se anula.
	vieja := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "800", linea(l.m(), "1")))
	l.base.Ejecutar(t, `UPDATE ventas SET creado_en = creado_en - interval '32 days' WHERE id = $1`, vieja["id"])
	l.dueno.espera(t, 409, "mes_cerrado", "POST", "/v1/ventas/"+vieja["id"].(string)+"/anular", motivo)
}

func TestDevoluciones(t *testing.T) {
	l := abrirLocal(t)
	efectivo := l.dueno.promocion(t, objeto{"tipo": "medio_pago", "porcentaje": "10", "medio_pago": "efectivo"})
	l.n.PonerPrecio(t, l.centro, l.s(), "33.35")
	// 3 × 33,35 = 100,05, menos 10% = 90,04 (el descuento, 10,005, redondea a 10,01).
	v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", con(venta(t, l.centro, "90.04", linea(l.s(), "3")), "promocion_medio_id", efectivo))
	ruta := "/v1/ventas/" + v["id"].(string) + "/devoluciones"
	lineaID := v["lineas"].([]any)[0].(objeto)["id"]
	devolver := func(cantidad string) objeto {
		return objeto{"id": dbtest.NuevoID(t), "medio_reintegro": "transferencia", "lineas": []objeto{{"venta_linea_id": lineaID, "cantidad": cantidad}}}
	}

	l.empleado.espera(t, 403, "rol_no_permitido", "POST", ruta, devolver("1"))
	l.encargadoNorte.espera(t, 403, "otra_sucursal", "POST", ruta, devolver("1"))
	l.encargado.espera(t, 409, "devuelve_de_mas", "POST", ruta, devolver("4"))
	l.encargado.espera(t, 422, "cantidad_invalida", "POST", ruta, devolver("0.5"))
	l.encargado.espera(t, 422, "cantidad_invalida", "POST", ruta, devolver("0"))
	repetida := devolver("1")
	repetida["lineas"] = []objeto{{"venta_linea_id": lineaID, "cantidad": "1"}, {"venta_linea_id": lineaID, "cantidad": "1"}}
	l.encargado.espera(t, 422, "linea_repetida", "POST", ruta, repetida)
	ajena := devolver("1")
	ajena["lineas"] = []objeto{{"venta_linea_id": uuid.NewString(), "cantidad": "1"}}
	l.encargado.espera(t, 404, "no_existe", "POST", ruta, ajena)

	una := devolver("1")
	conUna := l.encargado.espera(t, 201, "", "POST", ruta, una)
	if d := conUna["devoluciones"].([]any)[0].(objeto); d["total"] != "30.01" || d["numero"] != "0001-00000001" {
		t.Errorf("la primera = %v", d)
	}
	l.encargado.espera(t, 200, "", "POST", ruta, una)
	l.encargado.espera(t, 409, "con_devoluciones", "POST", "/v1/ventas/"+v["id"].(string)+"/anular", objeto{"motivo": "No"})

	// La que completa la línea reintegra lo que falta: 90,04 - 30,01 = 60,03.
	completa := l.dueno.espera(t, 201, "", "POST", ruta, devolver("2"))
	if d := completa["devoluciones"].([]any)[1].(objeto); d["total"] != "60.03" {
		t.Errorf("la segunda = %v", d)
	}
	l.dueno.espera(t, 409, "devuelve_de_mas", "POST", ruta, devolver("1"))
	if got := l.n.Stock(t, l.centro, l.s()); got != "10.000 a 400.0000" {
		t.Errorf("stock = %s", got)
	}
	l.n.RevisarStock(t)

	anulada := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "800", linea(l.m(), "1")))
	l.dueno.espera(t, 200, "", "POST", "/v1/ventas/"+anulada["id"].(string)+"/anular", objeto{"motivo": "Error"})
	lineaID = anulada["lineas"].([]any)[0].(objeto)["id"]
	l.dueno.espera(t, 409, "venta_anulada", "POST", "/v1/ventas/"+anulada["id"].(string)+"/devoluciones", devolver("1"))
}

// Dos personas devuelven la misma venta a la vez, o una la anula mientras otra
// la devuelve: entra una sola.
func TestDevolverYAnularALaVez(t *testing.T) {
	l := abrirLocal(t)
	for range 5 {
		v := l.empleado.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "1000", linea(l.s(), "1")))
		ruta := "/v1/ventas/" + v["id"].(string)
		devolucion := func() objeto {
			return objeto{"id": dbtest.NuevoID(t), "medio_reintegro": "efectivo",
				"lineas": []objeto{{"venta_linea_id": v["lineas"].([]any)[0].(objeto)["id"], "cantidad": "1"}}}
		}
		a, b := devolucion(), devolucion()
		var espera sync.WaitGroup
		estados := make(chan int, 3)
		mandar := func(ruta string, cuerpo objeto) {
			estado, _ := l.dueno.mandar(t, "POST", ruta, cuerpo)
			estados <- estado
		}
		espera.Go(func() { mandar(ruta+"/devoluciones", a) })
		espera.Go(func() { mandar(ruta+"/devoluciones", b) })
		espera.Go(func() { mandar(ruta+"/anular", objeto{"motivo": "A la vez"}) })
		espera.Wait()
		close(estados)
		bien := 0
		for e := range estados {
			if e < 300 {
				bien++
			}
		}
		if bien != 1 || l.n.Stock(t, l.centro, l.s()) != "10.000 a 400.0000" {
			t.Fatalf("entraron %d, y quedó %s", bien, l.n.Stock(t, l.centro, l.s()))
		}
	}
	l.n.RevisarStock(t)
}

func TestListarVentas(t *testing.T) {
	l := abrirLocal(t)
	var ids []string
	for i := range 5 {
		sucursal := l.centro
		if i == 4 {
			sucursal = l.norte
		}
		v := l.dueno.espera(t, 201, "", "POST", "/v1/ventas", venta(t, sucursal, "800", linea(l.m(), "1")))
		ids = append(ids, v["id"].(string))
	}
	listar := func(s sesion, consulta string) (vistos []string, siguiente any) {
		t.Helper()
		r := s.espera(t, 200, "", "GET", "/v1/ventas"+consulta, nil)
		for _, v := range r["items"].([]any) {
			vistos = append(vistos, v.(objeto)["id"].(string))
		}
		return vistos, r["siguiente"]
	}

	// De a dos, sin repetir ni saltear, de la más nueva a la más vieja.
	var todas []string
	consulta := "?limite=2"
	for {
		pagina, siguiente := listar(l.dueno, consulta)
		todas = append(todas, pagina...)
		if siguiente == nil {
			break
		}
		consulta = "?limite=2&despues=" + siguiente.(string)
	}
	if fmt.Sprint(todas) != fmt.Sprint([]string{ids[4], ids[3], ids[2], ids[1], ids[0]}) {
		t.Errorf("todas = %v, se crearon %v", todas, ids)
	}

	hoy := time.Now().In(zonaArgentina(t)).Format("2006-01-02")
	for consulta, esperadas := range map[string]int{
		"?numero=0001-00000002":                     1,
		"?numero=1":                                 2, // la primera de cada sucursal
		"?sucursal_id=" + l.norte.String():          1,
		"?fecha=" + hoy:                             5,
		"?fecha=2020-01-01":                         0,
		"?numero=2&sucursal_id=" + l.norte.String(): 0,
	} {
		if vistas, _ := listar(l.dueno, consulta); len(vistas) != esperadas {
			t.Errorf("%s: %d ventas, se esperaban %d", consulta, len(vistas), esperadas)
		}
	}
	if vistas, _ := listar(l.empleado, ""); len(vistas) != 4 {
		t.Errorf("el empleado de Centro ve %d", len(vistas))
	}
	l.empleado.espera(t, 403, "otra_sucursal", "GET", "/v1/ventas?sucursal_id="+l.norte.String(), nil)
	l.empleado.espera(t, 403, "otra_sucursal", "GET", "/v1/ventas/"+ids[4], nil)
	l.dueno.espera(t, 422, "numero_invalido", "GET", "/v1/ventas?numero=hola", nil)
	l.dueno.espera(t, 400, "cursor_invalido", "GET", "/v1/ventas?despues=hola", nil)
	otro := l.base.CrearNegocio(t)
	l.como(otro.Dueno, otro.ID).espera(t, 404, "no_existe", "GET", "/v1/ventas/"+ids[0], nil)
}

func TestPromociones(t *testing.T) {
	l := abrirLocal(t)
	base := objeto{"nombre": "Semana del casco", "tipo": "porcentaje", "porcentaje": "15", "sucursal_id": l.centro,
		"producto_ids": []uuid.UUID{l.casco.ID}, "desde": "2026-01-01", "hasta": "2099-12-31"}
	casos := []struct {
		nombre string
		quien  sesion
		cambio []any
		estado int
		codigo string
	}{
		{"un empleado", l.empleado, nil, 403, "rol_no_permitido"},
		{"el encargado de otra sucursal", l.encargadoNorte, nil, 403, "otra_sucursal"},
		{"el encargado, para todas", l.encargado, []any{"sucursal_id", nil}, 403, "rol_no_permitido"},
		{"más de 100%", l.dueno, []any{"porcentaje", "100.01"}, 422, "promocion_invalida"},
		{"sin alcance", l.dueno, []any{"producto_ids", []string{}}, 422, "promocion_invalida"},
		{"de cantidad sin datos", l.dueno, []any{"tipo", "cantidad", "porcentaje", nil}, 400, "pedido_invalido"},
		{"termina antes de empezar", l.dueno, []any{"desde", "2099-12-31", "hasta", "2099-12-30"}, 422, "promocion_invalida"},
		{"ya terminó", l.dueno, []any{"hasta", "2026-01-02"}, 422, "promocion_invalida"},
		{"un producto que no existe", l.dueno, []any{"producto_ids", []string{uuid.NewString()}}, 404, "no_existe"},
		{"por medio de pago con productos", l.dueno, []any{"tipo", "medio_pago", "medio_pago", "efectivo"}, 422, "promocion_invalida"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			c.quien.espera(t, c.estado, c.codigo, "POST", "/v1/promociones", con(base, c.cambio...))
		})
	}
	sinPorcentaje := con(base, "tipo", "cantidad", "lleva", 2, "paga", 2, "combina_variantes", true, "gratis", "menor_precio")
	delete(sinPorcentaje, "porcentaje")
	l.dueno.espera(t, 422, "promocion_invalida", "POST", "/v1/promociones", sinPorcentaje)

	deCentro := l.encargado.espera(t, 201, "", "POST", "/v1/promociones", base)["id"].(string)
	global := l.dueno.espera(t, 201, "", "POST", "/v1/promociones", con(base, "sucursal_id", nil))["id"].(string)

	contar := func(s sesion, consulta string) int {
		t.Helper()
		resp := s.responder(t, "GET", "/v1/promociones"+consulta, nil)
		return strings.Count(resp.Body.String(), `"vigente"`)
	}
	if a, b := contar(l.empleado, ""), contar(l.empleadoNorte, ""); a != 2 || b != 1 {
		t.Errorf("Centro ve %d y Norte %d", a, b)
	}

	l.encargado.espera(t, 403, "rol_no_permitido", "PATCH", "/v1/promociones/"+global, objeto{"activa": false})
	l.encargadoNorte.espera(t, 403, "otra_sucursal", "PATCH", "/v1/promociones/"+deCentro, objeto{"activa": false})
	l.encargado.espera(t, 422, "promocion_invalida", "PATCH", "/v1/promociones/"+deCentro, objeto{"hasta": "2100-01-01"})
	corta := l.encargado.espera(t, 200, "", "PATCH", "/v1/promociones/"+deCentro, objeto{"hasta": "2026-06-30"})
	if corta["hasta"] != "2026-06-30" || corta["vigente"] != false {
		t.Errorf("acortada = %v", corta)
	}
	l.dueno.espera(t, 200, "", "PATCH", "/v1/promociones/"+global, objeto{"activa": false})
	if vigentes := contar(l.dueno, "?vigentes=true"); vigentes != 0 {
		t.Errorf("quedan %d vigentes", vigentes)
	}
	l.dueno.espera(t, 404, "no_existe", "PATCH", "/v1/promociones/"+uuid.NewString(), objeto{"activa": false})
}

func zonaArgentina(t *testing.T) *time.Location {
	t.Helper()
	zona, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatal(err)
	}
	return zona
}
