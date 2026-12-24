package inventario_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func TestRegistrarCompra(t *testing.T) {
	d := nuevoDeposito(t)
	proveedor := dbtest.NuevoID(t)
	d.base.Ejecutar(t, `INSERT INTO proveedores (id, negocio_id, nombre, creado_por) VALUES ($1, $2, 'Cascos SA', $3)`, proveedor, d.ID, d.DuenoID)
	tela := d.CrearProducto(t, "Tela").Variantes[0]
	d.base.Ejecutar(t, `UPDATE productos SET unidad = 'metro' WHERE negocio_id = $1 AND nombre = 'Tela'`, d.ID)

	// Las líneas vuelven en el orden en que se cargaron, no en el que se bloquean.
	pedido := d.nuevaCompra(t, d.centro, comprado(tela, "1.5", "0.3333"), comprado(d.l, "2", "5000"), comprado(d.s, "10", "1000.5"))
	pedido.ProveedorId = &proveedor
	doc, nueva, err := d.comprar(t.Context(), d.Dueno, pedido)
	if err != nil || !nueva {
		t.Fatalf("nueva = %v, %v", nueva, err)
	}
	if doc.Numero != "0001-00000001" || doc.Sucursal.Nombre != "Centro" || doc.Proveedor == nil || doc.Proveedor.Nombre != "Cascos SA" ||
		doc.Usuario != "Persona de prueba" || doc.AnuladoEn != nil {
		t.Errorf("la compra es %+v", doc)
	}
	// 1,5 × 0,3333 = 0,49995: cada línea se redondea antes de sumar.
	if doc.Total == nil || doc.Total.String() != "20005.5" {
		t.Errorf("el total es %v", doc.Total)
	}
	var descripciones []string
	for _, l := range doc.Lineas {
		descripciones = append(descripciones, l.Descripcion)
	}
	if !slices.Equal(descripciones, []string{"Tela", "Casco · L", "Casco · S"}) {
		t.Errorf("las líneas son %v", descripciones)
	}
	d.stockEs(t, d.centro, d.s, "10.000 a 1000.5000")
	d.stockEs(t, d.centro, tela, "1.500 a 0.3333")

	// Otra a otro costo recalcula el promedio, solo en esa sucursal.
	segunda := d.compraHecha(t, d.centro, comprado(d.s, "10", "1500"))
	if segunda.Numero != "0001-00000002" || segunda.Proveedor != nil {
		t.Errorf("la segunda es %+v", segunda)
	}
	if otra := d.compraHecha(t, d.norte, comprado(d.s, "1", "9000")); otra.Numero != "0002-00000001" {
		t.Errorf("cada sucursal se numera aparte: %s", otra.Numero)
	}
	d.stockEs(t, d.centro, d.s, "20.000 a 1250.2500")
	d.stockEs(t, d.norte, d.s, "1.000 a 9000.0000")
	d.RevisarStock(t)
}

func TestRegistrarCompraRechazos(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	archivado, activo := dbtest.NuevoID(t), dbtest.NuevoID(t)
	d.base.Ejecutar(t, `INSERT INTO proveedores (id, negocio_id, nombre, archivado_en, creado_por) VALUES ($1, $2, 'Viejo', now(), $3)`, archivado, d.ID, d.DuenoID)
	d.base.Ejecutar(t, `INSERT INTO proveedores (id, negocio_id, nombre, creado_por) VALUES ($1, $2, 'Ajeno', $3)`, activo, ajeno.ID, ajeno.DuenoID)
	cerrada := d.CrearSucursal(t, "Cerrada")
	d.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, cerrada)
	viejo := d.CrearProducto(t, "Viejo").Variantes[0]
	d.base.Ejecutar(t, `UPDATE variantes SET archivado_en = now() WHERE id = $1`, viejo)

	uno := []contrato.CompraLineaNueva{comprado(d.s, "1", "100")}
	casos := []struct {
		nombre   string
		quien    auth.Identidad
		sucursal uuid.UUID
		prov     *uuid.UUID
		lineas   []contrato.CompraLineaNueva
		codigo   string
	}{
		{"un empleado", d.empleado, d.centro, nil, uno, "rol_no_permitido"},
		{"un encargado en otra sucursal", d.encargado, d.norte, nil, uno, "otra_sucursal"},
		{"alguien de otro negocio", ajeno.Dueno, d.centro, nil, uno, "sin_acceso"},
		{"en una sucursal de otro negocio", d.Dueno, ajeno.centro, nil, uno, "no_existe"},
		{"en una sucursal archivada", d.Dueno, cerrada, nil, uno, "sucursal_archivada"},
		{"a un proveedor de otro negocio", d.Dueno, d.centro, &activo, uno, "no_existe"},
		{"a un proveedor archivado", d.Dueno, d.centro, &archivado, uno, "proveedor_archivado"},
		{"una variante de otro negocio", d.Dueno, d.centro, nil, []contrato.CompraLineaNueva{comprado(ajeno.s, "1", "100")}, "no_existe"},
		{"una variante archivada", d.Dueno, d.centro, nil, []contrato.CompraLineaNueva{comprado(viejo, "1", "100")}, "variante_archivada"},
		{"medio casco", d.Dueno, d.centro, nil, []contrato.CompraLineaNueva{comprado(d.s, "1.5", "100")}, "cantidad_con_decimales"},
		{"cero cascos", d.Dueno, d.centro, nil, []contrato.CompraLineaNueva{comprado(d.s, "0", "100")}, "cantidad_en_cero"},
		{"dos veces lo mismo", d.Dueno, d.centro, nil, append(slices.Clone(uno), uno...), "variante_repetida"},
		{"un total que no entra", d.Dueno, d.centro, nil, []contrato.CompraLineaNueva{comprado(d.s, "999999999", "9999999999")}, "total_muy_grande"},
	}
	for _, c := range casos {
		pedido := d.nuevaCompra(t, c.sucursal, c.lineas...)
		pedido.ProveedorId = c.prov
		_, _, err := d.comprar(t.Context(), c.quien, pedido)
		exigirProblema(t, c.nombre, err, c.codigo)
	}
	d.Vencer(t, 1)
	_, _, err := d.comprar(t.Context(), d.Dueno, d.nuevaCompra(t, d.centro, uno...))
	exigirProblema(t, "con la cuenta vencida", err, "solo_lectura")

	if compras := d.base.Valor(t, `SELECT count(*) FROM compras WHERE negocio_id = $1`, d.ID); compras != "0" {
		t.Errorf("quedaron %s compras", compras)
	}
	if ultimo := d.base.Valor(t, `SELECT max(ultimo) FROM contadores WHERE negocio_id = $1`, d.ID); ultimo != "0" {
		t.Errorf("una compra rechazada gastó el número %s", ultimo)
	}
	d.RevisarStock(t)
}

func TestReintentarUnaCompra(t *testing.T) {
	d := nuevoDeposito(t)
	pedido := d.nuevaCompra(t, d.centro, comprado(d.s, "10", "1000"))

	var espera sync.WaitGroup
	nuevas := make([]bool, 4)
	for i := range nuevas {
		espera.Go(func() {
			doc, nueva, err := d.comprar(t.Context(), d.encargado, pedido)
			if err != nil || doc.Id != pedido.Id || doc.Numero != "0001-00000001" {
				t.Errorf("a la vez: %+v, %v", doc, err)
			}
			nuevas[i] = nueva
		})
	}
	espera.Wait()
	exigirUnoNuevo(t, nuevas)
	d.stockEs(t, d.centro, d.s, "10.000 a 1000.0000")

	otroContenido := pedido
	otroContenido.Lineas = []contrato.CompraLineaNueva{comprado(d.s, "11", "1000")}
	_, _, err := d.comprar(t.Context(), d.encargado, otroContenido)
	exigirProblema(t, "el mismo ID con otra cantidad", err, "id_con_otro_contenido")
	// Otra persona recibe siempre lo mismo, coincida o no: no se entera de nada.
	for _, otra := range []auth.Identidad{d.empleado, d.encargadoNorte, d.Dueno} {
		_, _, err = d.comprar(t.Context(), otra, pedido)
		exigirProblema(t, "otra persona con ese ID", err, "id_con_otro_contenido")
	}
	ajeno := nuevoDeposito(t)
	pedido.SucursalId, pedido.Lineas = ajeno.centro, []contrato.CompraLineaNueva{comprado(ajeno.s, "10", "1000")}
	_, _, err = ajeno.comprar(t.Context(), ajeno.Dueno, pedido)
	exigirProblema(t, "ese ID en otro negocio", err, "id_en_uso")
	d.RevisarStock(t)
	ajeno.RevisarStock(t)
}

// El encargado ve el costo de las que cargó él y de ninguna otra.
func TestQuienVeElCostoDeUnaCompra(t *testing.T) {
	d := nuevoDeposito(t)
	propia, _, err := d.comprar(t.Context(), d.encargado, d.nuevaCompra(t, d.centro, comprado(d.s, "2", "1000")))
	if err != nil {
		t.Fatal(err)
	}
	delDueno := d.compraHecha(t, d.centro, comprado(d.s, "2", "3000"))

	ver := func(quien auth.Identidad, id uuid.UUID) (contrato.Compra, error) {
		r, err := d.m.VerCompra(auth.ConIdentidad(t.Context(), quien), contrato.VerCompraRequestObject{Id: id, Params: contrato.VerCompraParams{XNegocioId: d.ID}})
		if err != nil {
			return contrato.Compra{}, err
		}
		return contrato.Compra(r.(contrato.VerCompra200JSONResponse)), nil
	}
	for _, c := range []struct {
		nombre string
		quien  auth.Identidad
		id     uuid.UUID
		total  string // vacío si no lo ve
	}{
		{"el dueño, la suya", d.Dueno, delDueno.Id, "6000"},
		{"el dueño, la del encargado", d.Dueno, propia.Id, "2000"},
		{"el encargado, la suya", d.encargado, propia.Id, "2000"},
		{"el encargado, la del dueño", d.encargado, delDueno.Id, ""},
	} {
		doc, err := ver(c.quien, c.id)
		if err != nil {
			t.Errorf("%s: %v", c.nombre, err)
			continue
		}
		if c.total == "" {
			exigirSinCostos(t, c.nombre, doc)
		} else if doc.Total == nil || doc.Total.String() != c.total || doc.Lineas[0].CostoUnitario == nil {
			t.Errorf("%s: el total es %v", c.nombre, doc.Total)
		}
	}
	ajeno := nuevoDeposito(t)
	for _, c := range []struct {
		nombre string
		quien  auth.Identidad
		id     uuid.UUID
		codigo string
	}{
		{"un empleado", d.empleado, propia.Id, "rol_no_permitido"},
		{"el encargado de otra sucursal", d.encargadoNorte, propia.Id, "otra_sucursal"},
		{"una de otro negocio", d.Dueno, ajeno.compraHecha(t, ajeno.centro, comprado(ajeno.s, "1", "1")).Id, "no_existe"},
	} {
		_, err := ver(c.quien, c.id)
		exigirProblema(t, c.nombre, err, c.codigo)
	}

	// En el listado y al anular, lo mismo.
	items, _, err := d.pedirCompras(t, d.encargado, contrato.ListarComprasParams{})
	if err != nil || len(items) != 2 {
		t.Fatalf("listar: %v, %v", items, err)
	}
	exigirSinCostos(t, "el listado, la del dueño", items[0])
	if items[1].Total == nil {
		t.Error("el listado no le muestra al encargado el total de la suya")
	}
	anulada, err := d.anular(t.Context(), d.encargado, delDueno.Id)
	if err != nil || anulada.AnuladoEn == nil {
		t.Fatalf("anular la del dueño: %+v, %v", anulada, err)
	}
	exigirSinCostos(t, "anular la del dueño", anulada)
	d.RevisarStock(t)
}

func TestAnularCompra(t *testing.T) {
	d := nuevoDeposito(t)
	primera := d.compraHecha(t, d.centro, comprado(d.s, "10", "1000"), comprado(d.m2, "3", "500"))
	d.compraHecha(t, d.centro, comprado(d.s, "10", "1300"))
	d.stockEs(t, d.centro, d.s, "20.000 a 1150.0000")

	// Con entradas posteriores, pero sin salidas: queda como si no hubiera existido.
	doc, err := d.anular(t.Context(), d.Dueno, primera.Id)
	if err != nil || doc.AnuladoEn == nil || doc.MotivoAnulacion == nil || *doc.MotivoAnulacion != "me equivoqué" {
		t.Fatalf("anular: %+v, %v", doc, err)
	}
	d.stockEs(t, d.centro, d.s, "10.000 a 1300.0000")
	d.stockEs(t, d.centro, d.m2, "0.000 a 0.0000")
	movimiento := d.base.Valor(t, `SELECT cantidad || ' a ' || costo_unitario FROM movimientos_stock
		WHERE negocio_id = $1 AND variante_id = $2 AND tipo = 'anulacion_compra' AND documento_id = $3`, d.ID, d.s, primera.Id)
	if movimiento != "-10.000 a 1000.0000" {
		t.Errorf("el movimiento es %q", movimiento)
	}

	// Otra vez, y con otro motivo: devuelve lo mismo y no cambia nada.
	r, err := d.m.AnularCompra(auth.ConIdentidad(t.Context(), d.encargado), contrato.AnularCompraRequestObject{
		Id: primera.Id, Params: contrato.AnularCompraParams{XNegocioId: d.ID}, Body: &contrato.Motivo{Motivo: "otro"},
	})
	if err != nil {
		t.Fatalf("anular dos veces: %v", err)
	}
	if otra := contrato.Compra(r.(contrato.AnularCompra200JSONResponse)); !otra.AnuladoEn.Equal(*doc.AnuladoEn) || *otra.MotivoAnulacion != "me equivoqué" {
		t.Errorf("la segunda vez cambió: %+v", otra)
	}
	d.stockEs(t, d.centro, d.s, "10.000 a 1300.0000")

	// Después de quedar en cero, la próxima compra pone su propio costo.
	d.compraHecha(t, d.centro, comprado(d.m2, "2", "700"))
	d.stockEs(t, d.centro, d.m2, "2.000 a 700.0000")
	d.RevisarStock(t)
}

// El caso de la tabla de ADR-0013: hay stock de sobra, pero la cuenta daría un
// costo de −8.000.
func TestAnularCompraConSalidas(t *testing.T) {
	d := nuevoDeposito(t)
	primera := d.compraHecha(t, d.centro, comprado(d.l, "1", "10"), comprado(d.s, "10", "1000"))
	if err := d.vender(t.Context(), d.centro, "9", d.s); err != nil {
		t.Fatal(err)
	}
	segunda := d.compraHecha(t, d.centro, comprado(d.s, "10", "100"))
	d.stockEs(t, d.centro, d.s, "11.000 a 181.8182")

	_, err := d.anular(t.Context(), d.Dueno, primera.Id)
	exigirProblema(t, "con una venta después", err, "compra_con_salidas")
	if !strings.Contains(err.Error(), "Casco · S") || !strings.Contains(err.Error(), "ajuste") {
		t.Errorf("el error no dice qué producto ni qué hacer: %v", err)
	}
	// La otra línea no tenía salidas, pero o se anula todo o nada.
	d.stockEs(t, d.centro, d.l, "1.000 a 10.0000")
	d.stockEs(t, d.centro, d.s, "11.000 a 181.8182")

	// La venta fue antes que la segunda, y las de otra sucursal no cuentan.
	d.compraHecha(t, d.norte, comprado(d.s, "1", "1"))
	if err := d.vender(t.Context(), d.norte, "1", d.s); err != nil {
		t.Fatal(err)
	}
	if _, err := d.anular(t.Context(), d.encargado, segunda.Id); err != nil {
		t.Errorf("sin salidas posteriores: %v", err)
	}
	d.stockEs(t, d.centro, d.s, "1.000 a 1000.0002") // el redondeo del promedio

	// Un ajuste y una transferencia también son salidas. Y un ajuste que suma entra
	// al promedio que dejó la compra: con ese adentro, sacarla daría un costo falso.
	for nombre, sacar := range map[string]func() error{
		"un ajuste": func() error {
			_, _, err := d.ajustar(t.Context(), d.Dueno, d.nuevoAjuste(t, d.centro, d.m2, "-1", ""))
			return err
		},
		"un ajuste que suma": func() error {
			_, _, err := d.ajustar(t.Context(), d.Dueno, d.nuevoAjuste(t, d.centro, d.m2, "1", ""))
			return err
		},
		"una transferencia": func() error {
			_, _, err := d.transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, d.centro, d.norte, "1", d.m2))
			return err
		},
	} {
		compra := d.compraHecha(t, d.centro, comprado(d.m2, "5", "100"))
		if err := sacar(); err != nil {
			t.Fatalf("%s: %v", nombre, err)
		}
		_, err := d.anular(t.Context(), d.Dueno, compra.Id)
		exigirProblema(t, "con "+nombre+" después", err, "compra_con_salidas")
	}
	d.RevisarStock(t)
}

// Dos regalados y uno a $1.000 dan un promedio de 333,3333. Al anular la compra
// paga, la cuenta da −0,0001 por el redondeo: tiene que quedar en cero.
func TestAnularCompraNoDejaUnCostoNegativo(t *testing.T) {
	d := nuevoDeposito(t)
	d.compraHecha(t, d.centro, comprado(d.s, "2", "0"))
	paga := d.compraHecha(t, d.centro, comprado(d.s, "1", "1000"))
	d.stockEs(t, d.centro, d.s, "3.000 a 333.3333")
	if _, err := d.anular(t.Context(), d.Dueno, paga.Id); err != nil {
		t.Fatal(err)
	}
	d.stockEs(t, d.centro, d.s, "2.000 a 0.0000")
	d.RevisarStock(t)
}

// Anular una compra se lleva justo lo que ella trajo, así que no impide anular
// las anteriores: el promedio sigue siendo reversible.
func TestAnularDosCompras(t *testing.T) {
	d := nuevoDeposito(t)
	primera := d.compraHecha(t, d.centro, comprado(d.s, "10", "100"))
	segunda := d.compraHecha(t, d.centro, comprado(d.s, "10", "200"))
	tercera := d.compraHecha(t, d.centro, comprado(d.s, "5", "400"))
	for _, c := range []contrato.Compra{segunda, primera} {
		if _, err := d.anular(t.Context(), d.Dueno, c.Id); err != nil {
			t.Fatal(err)
		}
	}
	d.stockEs(t, d.centro, d.s, "5.000 a 400.0000")
	if _, err := d.anular(t.Context(), d.Dueno, tercera.Id); err != nil {
		t.Fatal(err)
	}
	d.RevisarStock(t)
}

func TestAnularCompraRechazos(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	compra := d.compraHecha(t, d.centro, comprado(d.s, "1", "100"))
	for _, c := range []struct {
		nombre string
		quien  auth.Identidad
		id     uuid.UUID
		codigo string
	}{
		{"un empleado", d.empleado, compra.Id, "rol_no_permitido"},
		{"el encargado de otra sucursal", d.encargadoNorte, compra.Id, "otra_sucursal"},
		{"alguien de otro negocio", ajeno.Dueno, compra.Id, "sin_acceso"},
		{"una de otro negocio", d.Dueno, ajeno.compraHecha(t, ajeno.centro, comprado(ajeno.s, "1", "1")).Id, "no_existe"},
	} {
		_, err := d.anular(t.Context(), c.quien, c.id)
		exigirProblema(t, c.nombre, err, c.codigo)
	}

	anulada := d.compraHecha(t, d.centro, comprado(d.l, "1", "100"))
	if _, err := d.anular(t.Context(), d.Dueno, anulada.Id); err != nil {
		t.Fatal(err)
	}
	d.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, d.centro)
	_, err := d.anular(t.Context(), d.Dueno, compra.Id)
	exigirProblema(t, "con la sucursal archivada", err, "sucursal_archivada")
	if _, err := d.anular(t.Context(), d.Dueno, anulada.Id); err != nil {
		t.Errorf("la que ya estaba anulada, con la sucursal archivada: %v", err)
	}
	d.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = NULL WHERE id = $1`, d.centro)
	d.Vencer(t, 1)
	_, err = d.anular(t.Context(), d.Dueno, compra.Id)
	exigirProblema(t, "con la cuenta vencida", err, "solo_lectura")
	d.stockEs(t, d.centro, d.s, "1.000 a 100.0000")
	d.RevisarStock(t)
}

// Anulan y venden la misma mercadería a la vez: gana uno solo.
func TestAnularCompraMientrasSeVende(t *testing.T) {
	d := nuevoDeposito(t)
	for range 15 {
		compra := d.compraHecha(t, d.centro, comprado(d.s, "1", "100"))
		var alAnular, alVender error
		var espera sync.WaitGroup
		espera.Go(func() { _, alAnular = d.anular(t.Context(), d.Dueno, compra.Id) })
		espera.Go(func() { alVender = d.vender(t.Context(), d.centro, "1", d.s) })
		espera.Wait()
		resultado := codigoDelProblema(alAnular) + "|" + codigoDelProblema(alVender)
		if resultado != "compra_con_salidas|" && resultado != "|sin_stock" {
			t.Fatalf("anular|vender dio %q", resultado)
		}
		if hay := d.Stock(t, d.centro, d.s); !strings.HasPrefix(hay, "0.000") {
			t.Fatalf("quedó %s", hay)
		}
	}
	d.RevisarStock(t)
}

// Archivan un producto mientras entra su primera compra: o queda archivado sin
// stock, o activo con stock. Nunca archivado con mercadería adentro.
func TestArchivarMientrasEntraMercaderia(t *testing.T) {
	d := nuevoDeposito(t)
	for range 15 {
		p := d.CrearProducto(t, "Guante")
		archivar := true
		var alArchivar, alComprar error
		var espera sync.WaitGroup
		espera.Go(func() {
			_, alArchivar = d.m.CambiarProducto(auth.ConIdentidad(t.Context(), d.Dueno), contrato.CambiarProductoRequestObject{
				Id: p.ID, Params: contrato.CambiarProductoParams{XNegocioId: d.ID}, Body: &contrato.ProductoCambios{Archivado: &archivar},
			})
		})
		espera.Go(func() {
			_, _, alComprar = d.comprar(t.Context(), d.Dueno, d.nuevaCompra(t, d.centro, comprado(p.Variantes[0], "1", "100")))
		})
		espera.Wait()
		resultado := codigoDelProblema(alArchivar) + "|" + codigoDelProblema(alComprar)
		if resultado != "todavia_hay_stock|" && resultado != "|variante_archivada" {
			t.Fatalf("archivar|comprar dio %q", resultado)
		}
	}
	d.RevisarStock(t)
}

// La anulan cuatro a la vez: se descuenta una sola vez, y nadie recibe un error.
func TestAnularCompraVariosALaVez(t *testing.T) {
	d := nuevoDeposito(t)
	d.compraHecha(t, d.centro, comprado(d.s, "5", "100"))
	gente := make([]deposito, 4)
	for i := range gente {
		gente[i] = d
		gente[i].m = otroManejador(t, d.base)
	}
	for range 8 {
		compra := d.compraHecha(t, d.centro, comprado(d.s, "1", "100"))
		var espera sync.WaitGroup
		for _, d := range gente {
			espera.Go(func() {
				if doc, err := d.anular(t.Context(), d.Dueno, compra.Id); err != nil || doc.AnuladoEn == nil {
					t.Errorf("anular: %+v, %v", doc, err)
				}
			})
		}
		espera.Wait()
		d.stockEs(t, d.centro, d.s, "5.000 a 100.0000")
	}
	d.RevisarStock(t)
}

// Dos ventas de la última unidad: una sola gana (ADR-0013).
func TestDosVentasDeLaUltimaUnidad(t *testing.T) {
	d := nuevoDeposito(t)
	for range 10 {
		d.compraHecha(t, d.centro, comprado(d.s, "1", "100"))
		resultados := make([]string, 2)
		var espera sync.WaitGroup
		for i := range resultados {
			espera.Go(func() { resultados[i] = codigoDelProblema(d.vender(t.Context(), d.centro, "1", d.s)) })
		}
		espera.Wait()
		slices.Sort(resultados)
		if !slices.Equal(resultados, []string{"", "sin_stock"}) {
			t.Fatalf("las ventas dieron %q", resultados)
		}
	}
	d.RevisarStock(t)
}

// Ventas, compras y anulaciones con las mismas variantes, cada una en otro
// orden: ninguna puede quedar esperando a otra para siempre (ADR-0013).
func TestDocumentosEnOrdenInverso(t *testing.T) {
	d := nuevoDeposito(t)
	talles := make([]string, 12)
	for i := range talles {
		talles[i] = string(rune('a' + i))
	}
	variantes := d.CrearProducto(t, "Guante", talles...).Variantes
	var lineas []contrato.CompraLineaNueva
	for _, v := range variantes {
		lineas = append(lineas, comprado(v, "100", "10"))
	}
	alReves := slices.Clone(lineas)
	slices.Reverse(alReves)
	d.compraHecha(t, d.centro, lineas...)

	const vueltas = 8
	comprar := func(lineas []contrato.CompraLineaNueva) func(context.Context, deposito) error {
		return func(ctx context.Context, d deposito) error {
			_, _, err := d.comprar(ctx, d.Dueno, d.nuevaCompra(t, d.centro, lineas...))
			return err
		}
	}
	vender := func(ctx context.Context, d deposito) error { return d.vender(ctx, d.centro, "1", variantes...) }
	var espera sync.WaitGroup
	for _, hacer := range []func(context.Context, deposito) error{comprar(lineas), comprar(alReves), vender, vender} {
		d := d
		d.m = otroManejador(t, d.base)
		espera.Go(func() {
			for range vueltas {
				if err := hacer(t.Context(), d); err != nil {
					t.Errorf("a la vez: %v", err)
				}
			}
		})
	}
	espera.Wait()
	for _, v := range variantes {
		d.stockEs(t, d.centro, v, "1684.000 a 10.0000") // 100 + 16 × 100 − 16
	}
	d.RevisarStock(t)
}
