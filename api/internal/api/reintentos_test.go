package api_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Un encargado no ve los costos del dueño (sección 2 de los requisitos). Repetir su
// compra con el mismo ID, probando costos, no le puede decir cuándo acertó.
func TestRepetirLoDeOtroNoDiceSiCoincide(t *testing.T) {
	l := abrirLocal(t)
	compra := objeto{"id": dbtest.NuevoID(t), "sucursal_id": l.centro,
		"lineas": []objeto{{"variante_id": l.s(), "cantidad": "5", "costo_unitario": "43750"}}}
	l.dueno.espera(t, 201, "", "POST", "/v1/compras", compra)

	for _, costo := range []string{"43000", "43750"} {
		probando := con(compra, "lineas", []objeto{{"variante_id": l.s(), "cantidad": "5", "costo_unitario": costo}})
		l.encargado.espera(t, 422, "id_con_otro_contenido", "POST", "/v1/compras", probando)
	}
	l.dueno.espera(t, 200, "", "POST", "/v1/compras", compra)
}

// El mismo pedido cuatro veces a la vez, muchas veces: uno crea y los otros tres
// reciben lo mismo (ADR-0026). Son los casos en los que el primero deja a los demás
// sin lo que piden: se lleva lo último, o devuelve lo que quedaba.
func TestElMismoPedidoALaVez(t *testing.T) {
	l := abrirLocal(t)
	ultima := func() objeto {
		l.base.Ejecutar(t, `UPDATE stock SET cantidad = 1 WHERE sucursal_id = $1 AND variante_id = $2`, l.centro, l.s())
		return venta(t, l.centro, "1000", linea(l.s(), "1"))
	}
	casos := []struct {
		nombre  string
		preparo func() (ruta string, cuerpo objeto)
	}{
		{"la venta de lo último", func() (string, objeto) { return "/v1/ventas", ultima() }},
		{"la devolución de todo", func() (string, objeto) {
			v := l.dueno.espera(t, 201, "", "POST", "/v1/ventas", ultima())
			return "/v1/ventas/" + v["id"].(string) + "/devoluciones", objeto{"id": dbtest.NuevoID(t), "medio_reintegro": "efectivo",
				"lineas": []objeto{{"venta_linea_id": v["lineas"].([]any)[0].(objeto)["id"], "cantidad": "1"}}}
		}},
		{"una transferencia", func() (string, objeto) {
			return "/v1/transferencias", objeto{"id": dbtest.NuevoID(t), "origen_id": l.centro, "destino_id": l.norte,
				"lineas": []objeto{{"variante_id": l.m(), "cantidad": "0.001"}}}
		}},
	}
	// Una transferencia mínima de algo que se vende suelto, para poder hacer muchas.
	l.base.Ejecutar(t, `UPDATE productos SET unidad = 'kg' WHERE id = $1`, l.casco.ID)

	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			for range 40 {
				ruta, cuerpo := c.preparo()
				var espera sync.WaitGroup
				respuestas := make([]string, 4)
				for i := range respuestas {
					espera.Go(func() {
						estado, r := l.dueno.mandar(t, "POST", ruta, cuerpo)
						respuestas[i] = fmt.Sprint(estado, " ", r["codigo"])
					})
				}
				espera.Wait()
				cuantas := map[string]int{}
				for _, r := range respuestas {
					cuantas[r]++
				}
				if cuantas["201 <nil>"] != 1 || cuantas["200 <nil>"] != 3 {
					t.Fatalf("respondió %v", cuantas)
				}
			}
		})
	}
}

// Importar, archivar una sucursal y elegir un plan bloquean el negocio y sus
// sucursales. Si cada uno lo hiciera en su orden, se quedarían esperando entre sí.
func TestImportarMientrasSeArchivaLaSucursal(t *testing.T) {
	l := abrirLocal(t)
	l.n.Contratar(t, "pro", 1)
	for i := range 15 {
		sucursal := l.n.CrearSucursal(t, fmt.Sprintf("Otra %d", i))
		var espera sync.WaitGroup
		var importar, archivar int
		espera.Go(func() {
			importar, _ = l.dueno.mandar(t, "POST", "/v1/importaciones", objeto{"id": dbtest.NuevoID(t), "sucursal_id": sucursal, "confirmar": true,
				"csv": fmt.Sprintf("producto,categoria,precio\nGuante %d,Guantes,100\n", i)})
		})
		espera.Go(func() { archivar, _ = l.dueno.mandar(t, "POST", "/v1/sucursales/"+sucursal.String()+"/archivar", nil) })
		espera.Wait()
		if importar >= 500 || archivar >= 500 {
			t.Fatalf("vuelta %d: importar %d, archivar %d", i, importar, archivar)
		}
	}
}

// Se vende lo último, se archiva el producto y después se anula la venta o la
// devuelven: la mercadería volvió, así que el producto vuelve a estar en uso. Si
// siguiera archivado, nadie vería ese stock y no se podría archivar la sucursal.
func TestLoQueVuelveSeDesarchiva(t *testing.T) {
	l := abrirLocal(t)
	motivo := objeto{"motivo": "Se arrepintió"}
	archivado := func(que string, id uuid.UUID) string {
		return l.base.Valor(t, `SELECT archivado_en IS NOT NULL FROM `+que+` WHERE id = $1`, id)
	}
	categoria := uuid.MustParse(l.base.Valor(t, `SELECT categoria_id FROM productos WHERE id = $1`, l.cubierta.ID))
	for _, c := range []struct {
		nombre string
		volver func(v objeto)
	}{
		{"anular", func(v objeto) { l.dueno.espera(t, 200, "", "POST", "/v1/ventas/"+v["id"].(string)+"/anular", motivo) }},
		{"devolver", func(v objeto) {
			l.dueno.espera(t, 201, "", "POST", "/v1/ventas/"+v["id"].(string)+"/devoluciones", objeto{"id": dbtest.NuevoID(t), "medio_reintegro": "efectivo",
				"lineas": []objeto{{"venta_linea_id": v["lineas"].([]any)[0].(objeto)["id"], "cantidad": "10"}}})
		}},
	} {
		v := l.dueno.espera(t, 201, "", "POST", "/v1/ventas", venta(t, l.centro, "5000", linea(l.rueda(), "10")))
		l.dueno.espera(t, 200, "", "PATCH", "/v1/productos/"+l.cubierta.ID.String(), objeto{"archivado": true})
		l.base.Ejecutar(t, `UPDATE variantes SET archivado_en = now() WHERE id = $1`, l.rueda())
		l.base.Ejecutar(t, `UPDATE categorias SET archivado_en = now() WHERE id = $1`, categoria)

		c.volver(v)
		if got := l.n.Stock(t, l.centro, l.rueda()); got != "10.000 a 200.0000" {
			t.Errorf("%s: quedó %s", c.nombre, got)
		}
		if archivado("productos", l.cubierta.ID) != "false" || archivado("variantes", l.rueda()) != "false" || archivado("categorias", categoria) != "false" {
			t.Errorf("%s: sigue archivado", c.nombre)
		}
	}
	l.n.RevisarStock(t)
}

// Al bajar de plan se puede archivar una sucursal con mercadería adentro (RN-29).
// Eso no puede impedir archivar el producto: no habría forma de sacar ese stock. Y
// si la sucursal se reabre, el stock se tiene que ver.
func TestElStockDeUnaSucursalArchivada(t *testing.T) {
	l := abrirLocal(t)
	l.n.Contratar(t, "pro", 2)
	l.base.Ejecutar(t, `UPDATE stock SET cantidad = 0 WHERE negocio_id = $1`, l.n.ID)
	l.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, l.norte)
	l.base.Ejecutar(t, `UPDATE stock SET cantidad = 3 WHERE sucursal_id = $1 AND variante_id = $2`, l.norte, l.s())

	ruta := "/v1/productos/" + l.casco.ID.String()
	l.dueno.espera(t, 200, "", "PATCH", ruta, objeto{"archivado": true})
	l.dueno.espera(t, 200, "", "POST", "/v1/sucursales/"+l.norte.String()+"/desarchivar", nil)
	if p := l.dueno.espera(t, 200, "", "GET", ruta, nil); p["archivado"] != false {
		t.Error("volvió a haber stock a la vista y el producto sigue archivado")
	}
	l.dueno.espera(t, 409, "todavia_hay_stock", "PATCH", ruta, objeto{"archivado": true})
}

// Un producto, un negocio o una sucursal se pueden llamar igual que otros. Si se
// pierde la respuesta y la persona vuelve a tocar el botón, el ID evita el doble.
func TestCrearDosVecesConElMismoID(t *testing.T) {
	l := abrirLocal(t)
	l.n.Contratar(t, "pro", 5)
	categoria := l.base.Valor(t, `SELECT categoria_id FROM productos WHERE id = $1`, l.casco.ID)
	for _, c := range []struct {
		ruta   string
		cuerpo objeto
	}{
		{"/v1/productos", objeto{"nombre": "Cinta aisladora", "categoria_id": categoria, "unidad": "unidad", "atributos": []string{}, "variantes": []objeto{{"valores": []string{}, "precio": "100"}}}},
		{"/v1/sucursales", objeto{"nombre": "Sur"}},
		{"/v1/negocios", objeto{"nombre": "Otro negocio", "condicion_iva": "monotributo"}},
	} {
		cuerpo := con(c.cuerpo, "id", dbtest.NuevoID(t))
		primero := l.dueno.espera(t, 201, "", "POST", c.ruta, cuerpo)
		segundo := l.dueno.espera(t, 201, "", "POST", c.ruta, cuerpo)
		if primero["id"] != cuerpo["id"].(uuid.UUID).String() || segundo["id"] != primero["id"] {
			t.Errorf("%s: el primero es %v y el segundo %v", c.ruta, primero["id"], segundo["id"])
		}
		l.dueno.espera(t, 422, "id_con_otro_contenido", "POST", c.ruta, con(cuerpo, "nombre", "Con otro nombre"))
		l.dueno.espera(t, 422, "id_invalido", "POST", c.ruta, con(cuerpo, "id", uuid.New()))
		// Sin ID sigue andando, y ahí sí son dos.
		if r := l.dueno.espera(t, 201, "", "POST", c.ruta, c.cuerpo); r["id"] == primero["id"] {
			t.Errorf("%s: sin ID devolvió el de antes", c.ruta)
		}
	}
	if got := l.base.Valor(t, `SELECT count(*) FROM productos WHERE nombre = 'Cinta aisladora' AND negocio_id = $1`, l.n.ID); got != "2" {
		t.Errorf("hay %s cintas", got)
	}

	// El ID de algo de otro negocio no sirve para verlo.
	ajeno := l.base.CrearNegocio(t)
	producto := ajeno.CrearProducto(t, "Ajeno")
	r := l.dueno.espera(t, 409, "id_en_uso", "POST", "/v1/productos", objeto{"id": producto.ID, "nombre": "Ajeno", "categoria_id": categoria,
		"unidad": "unidad", "atributos": []string{}, "variantes": []objeto{{"valores": []string{}, "precio": "100"}}})
	if len(r) == 0 || r["nombre"] != nil {
		t.Errorf("mostró algo del otro negocio: %v", r)
	}
	l.dueno.espera(t, 409, "id_en_uso", "POST", "/v1/negocios", objeto{"id": ajeno.ID, "nombre": "Negocio de prueba", "condicion_iva": "monotributo"})
}
