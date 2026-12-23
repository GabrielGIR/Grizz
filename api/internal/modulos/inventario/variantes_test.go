package inventario_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func TestAgregarVariante(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos := c.crearCategoria(t, "Cascos")
	conTalle, err := c.crearProducto(t, c.Dueno, conTalles(cascos, "Casco", "M"))
	c.espera(t, err, "")
	simple, err := c.crearProducto(t, c.Dueno, unProducto(cascos, "Llavero"))
	c.espera(t, err, "")
	archivado, err := c.crearProducto(t, c.Dueno, conTalles(cascos, "Viejo", "M"))
	c.espera(t, err, "")
	si, sku := true, "REPETIDO"
	_, err = c.cambiarProducto(t, c.Dueno, archivado.Id, contrato.ProductoCambios{Archivado: &si})
	c.espera(t, err, "")

	talle := func(valores ...string) contrato.VarianteNueva {
		return contrato.VarianteNueva{Valores: valores, Precio: numeroDePrueba("1500")}
	}
	conSKU := talle("XL")
	conSKU.Sku = &sku
	otraConSKU := talle("XXL")
	otraConSKU.Sku = &sku
	casos := []struct {
		nombre   string
		quien    auth.Identidad
		producto uuid.UUID
		variante contrato.VarianteNueva
		codigo   string
	}{
		{"empleado", c.empleado, conTalle.Id, talle("L"), "rol_no_permitido"},
		{"producto que no existe", c.Dueno, uuid.New(), talle("L"), "no_existe"},
		{"producto archivado", c.Dueno, archivado.Id, talle("L"), "producto_archivado"},
		{"producto sin atributos", c.Dueno, simple.Id, talle(), "una_sola_variante"},
		{"sin valor", c.Dueno, conTalle.Id, talle(), "otra_cantidad_de_valores"},
		{"la misma en minúsculas", c.Dueno, conTalle.Id, talle(" m "), "variante_existente"},
		{"dueño", c.Dueno, conTalle.Id, conSKU, ""},
		{"SKU repetido", c.Dueno, conTalle.Id, otraConSKU, "sku_repetido"},
		{"encargado, aunque se venda en otra", c.encargado, conTalle.Id, talle("S"), ""},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			_, err := c.agregarVariante(t, caso.quien, caso.producto, caso.variante)
			c.espera(t, err, caso.codigo)
		})
	}
	p, err := c.verProducto(t, c.Dueno, conTalle.Id)
	if err != nil || len(p.Variantes) != 3 {
		t.Fatalf("quedaron %d variantes, %v", len(p.Variantes), err)
	}
	if xl := p.Variantes[1]; c.precioEn(t, c.centro, xl.Id) != "1500.00" || c.precioEn(t, c.norte, xl.Id) != "1500.00" {
		t.Error("el dueño no puso el precio en todas")
	}
	if s := p.Variantes[2]; c.precioEn(t, c.centro, s.Id) != "1500.00" || c.precioEn(t, c.norte, s.Id) != "" {
		t.Error("el encargado puso un precio que no es de su sucursal, o no puso el suyo")
	}
	otro := nuevoCatalogo(t)
	_, err = otro.agregarVariante(t, otro.Dueno, conTalle.Id, talle("L"))
	c.espera(t, err, "no_existe")

	// La misma variante cargada dos veces a la vez queda una sola vez.
	for i := range 10 {
		var espera sync.WaitGroup
		for _, letra := range []string{"X", "x"} {
			espera.Go(func() { _, _ = c.agregarVariante(t, c.Dueno, conTalle.Id, talle(fmt.Sprint(i, letra))) })
		}
		espera.Wait()
		if p, err = c.verProducto(t, c.Dueno, conTalle.Id); err != nil || len(p.Variantes) != 4+i {
			t.Fatalf("a la vez: quedaron %d variantes, %v", len(p.Variantes), err)
		}
	}
}

func TestCambiarVariante(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos := c.crearCategoria(t, "Cascos")
	deTodas, err := c.crearProducto(t, c.Dueno, conTalles(cascos, "De todas", "M", "L", "XL"))
	c.espera(t, err, "")
	deCentro, err := c.crearProducto(t, c.encargado, conTalles(cascos, "De centro", "M", "L"))
	c.espera(t, err, "")
	m, l, xl := deTodas.Variantes[0].Id, deTodas.Variantes[1].Id, deTodas.Variantes[2].Id
	suyaM, suyaL := deCentro.Variantes[0].Id, deCentro.Variantes[1].Id
	c.CargarStock(t, c.norte, l, "2", "10")

	si, no, sku, codigo, vacio := true, false, "SKU-M", "779123", " "
	nuevo, igualMinuscula, repetido, dos := []string{" Mediano "}, []string{"mediano"}, []string{"l"}, []string{"M", "Rojo"}
	casos := []struct {
		nombre string
		quien  auth.Identidad
		id     uuid.UUID
		cambio contrato.VarianteCambios
		codigo string
	}{
		{"empleado", c.empleado, m, contrato.VarianteCambios{Sku: &sku}, "rol_no_permitido"},
		{"no existe", c.Dueno, uuid.New(), contrato.VarianteCambios{Sku: &sku}, "no_existe"},
		{"encargado, códigos de una de todas", c.encargado, m, contrato.VarianteCambios{Sku: &sku, CodigoBarras: &codigo}, ""},
		{"los mismos códigos otra vez", c.encargado, m, contrato.VarianteCambios{Sku: &sku, CodigoBarras: &codigo}, ""},
		{"SKU de otra", c.Dueno, l, contrato.VarianteCambios{Sku: &sku}, "sku_repetido"},
		{"código de otra", c.Dueno, l, contrato.VarianteCambios{CodigoBarras: &codigo}, "codigo_barras_repetido"},
		{"encargado, renombrar una de todas", c.encargado, m, contrato.VarianteCambios{Valores: &nuevo}, "vendido_en_otra_sucursal"},
		{"encargado, archivar una de todas", c.encargado, m, contrato.VarianteCambios{Archivada: &si}, "vendido_en_otra_sucursal"},
		{"dueño, renombrar", c.Dueno, m, contrato.VarianteCambios{Valores: &nuevo}, ""},
		{"dueño, solo cambiar mayúsculas", c.Dueno, m, contrato.VarianteCambios{Valores: &igualMinuscula}, ""},
		{"como otra", c.Dueno, m, contrato.VarianteCambios{Valores: &repetido}, "variante_existente"},
		{"otra cantidad de valores", c.Dueno, m, contrato.VarianteCambios{Valores: &dos}, "otra_cantidad_de_valores"},
		{"archivar con stock", c.Dueno, l, contrato.VarianteCambios{Archivada: &si}, "todavia_hay_stock"},
		{"archivar", c.Dueno, xl, contrato.VarianteCambios{Archivada: &si}, ""},
		{"encargado, archivar la suya", c.encargado, suyaM, contrato.VarianteCambios{Archivada: &si}, ""},
		{"archivar la última activa", c.encargado, suyaL, contrato.VarianteCambios{Archivada: &si}, "ultima_variante"},
		{"volver a abrir", c.encargado, suyaM, contrato.VarianteCambios{Archivada: &no}, ""},
	}
	// En orden: cada uno parte de cómo quedó el anterior.
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			_, err := c.cambiarVariante(t, caso.quien, caso.id, caso.cambio)
			c.espera(t, err, caso.codigo)
		})
	}
	p, err := c.cambiarVariante(t, c.Dueno, m, contrato.VarianteCambios{Sku: &vacio})
	if err != nil {
		t.Fatal(err)
	}
	if v := p.Variantes[0]; v.Valores[0] != "mediano" || v.Sku != nil || v.CodigoBarras == nil || *v.CodigoBarras != codigo || !p.Variantes[2].Archivada {
		t.Errorf("quedó %+v", p.Variantes)
	}
	otro := nuevoCatalogo(t)
	_, err = otro.cambiarVariante(t, otro.Dueno, m, contrato.VarianteCambios{Sku: &sku})
	c.espera(t, err, "no_existe")

	// Archivar las dos últimas a la vez: una tiene que quedar.
	for range 10 {
		var espera sync.WaitGroup
		for _, id := range []uuid.UUID{suyaM, suyaL} {
			espera.Go(func() { _, _ = c.cambiarVariante(t, c.Dueno, id, contrato.VarianteCambios{Archivada: &si}) })
		}
		espera.Wait()
		if activas := c.base.Valor(t, `SELECT count(*) FROM variantes WHERE producto_id = $1 AND archivado_en IS NULL`, deCentro.Id); activas != "1" {
			t.Fatalf("quedaron %s variantes activas", activas)
		}
		c.base.Ejecutar(t, `UPDATE variantes SET archivado_en = NULL WHERE producto_id = $1`, deCentro.Id)
	}
}

func TestFijarMinimo(t *testing.T) {
	c := nuevoCatalogo(t)
	p := c.CrearProducto(t, "Casco")
	v := p.Variantes[0]
	c.CargarStock(t, c.centro, v, "7", "50")
	fijar := func(quien auth.Identidad, variante, sucursal uuid.UUID, minimo *decimal.Decimal) (contrato.Producto, error) {
		r, err := c.m.FijarMinimo(c.como(t, quien), contrato.FijarMinimoRequestObject{
			Id: variante, Params: contrato.FijarMinimoParams{XNegocioId: c.ID}, Body: &contrato.MinimoNuevo{SucursalId: sucursal, Minimo: minimo},
		})
		if err != nil {
			return contrato.Producto{}, err
		}
		return contrato.Producto(r.(contrato.FijarMinimo200JSONResponse)), nil
	}
	cinco := numeroDePrueba("5")

	visto, err := fijar(c.encargado, v, c.centro, &cinco)
	if err != nil {
		t.Fatal(err)
	}
	if s := visto.Variantes[0].Sucursales; len(s) != 1 || !s[0].Minimo.Equal(cinco) || s[0].CostoPromedio != nil {
		t.Errorf("el encargado ve %+v", s)
	}
	if stock := c.Stock(t, c.centro, v); stock != "7.000 a 50.0000" {
		t.Errorf("fijar el mínimo cambió el stock: %s", stock)
	}
	// Donde nunca hubo stock, crea la fila en cero.
	_, err = fijar(c.Dueno, v, c.norte, &cinco)
	c.espera(t, err, "")
	if stock := c.Stock(t, c.norte, v); stock != "0.000 a 0.0000" {
		t.Errorf("en la otra sucursal quedó %q", stock)
	}
	visto, err = fijar(c.Dueno, v, c.centro, nil)
	if err != nil || visto.Variantes[0].Sucursales[0].Minimo != nil {
		t.Errorf("sacar el mínimo: %+v, %v", visto.Variantes, err)
	}
	c.RevisarStock(t)

	_, err = fijar(c.empleado, v, c.centro, &cinco)
	c.espera(t, err, "rol_no_permitido")
	_, err = fijar(c.encargado, v, c.norte, &cinco)
	c.espera(t, err, "otra_sucursal")
	_, err = fijar(c.Dueno, uuid.New(), c.centro, &cinco)
	c.espera(t, err, "no_existe")
	_, err = fijar(c.Dueno, v, uuid.New(), &cinco)
	c.espera(t, err, "no_existe")
	_, err = fijar(c.Dueno, nuevoCatalogo(t).CrearProducto(t, "Ajeno").Variantes[0], c.centro, &cinco)
	c.espera(t, err, "no_existe")
	c.Contratar(t, "basico", 1)
	_, err = fijar(c.Dueno, v, c.centro, &cinco)
	c.espera(t, err, "funcion_no_incluida")
}

func TestBuscarVariantes(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos := c.crearCategoria(t, "Cascos")
	sku, codigo, parecido := "17", "7790017", "CAM-17"
	camara := conTalles(cascos, "Cámara", "17 pulgadas", "18 pulgadas")
	camara.Variantes[0].Sku, camara.Variantes[0].CodigoBarras = &parecido, &codigo
	llave := unProducto(cascos, "Zapatilla")
	llave.Variantes[0].Sku = &sku
	crear := func(quien auth.Identidad, p contrato.ProductoNuevo) contrato.Producto {
		t.Helper()
		creado, err := c.crearProducto(t, quien, p)
		if err != nil {
			t.Fatal(err)
		}
		return creado
	}
	crear(c.Dueno, camara)
	zapatilla := crear(c.Dueno, llave)
	crear(c.Dueno, unProducto(cascos, "Aceite 100% sintético"))
	guantes := crear(c.encargadoDos, unProducto(cascos, "Guantes"))
	conArchivada := crear(c.Dueno, conTalles(cascos, "Bota", "40", "41"))
	viejo := crear(c.Dueno, unProducto(cascos, "Viejo"))
	si := true
	if _, err := c.cambiarVariante(t, c.Dueno, conArchivada.Variantes[0].Id, contrato.VarianteCambios{Archivada: &si}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.cambiarProducto(t, c.Dueno, viejo.Id, contrato.ProductoCambios{Archivado: &si}); err != nil {
		t.Fatal(err)
	}
	c.CargarStock(t, c.centro, zapatilla.Variantes[0].Id, "3", "700")

	buscar := func(t *testing.T, quien auth.Identidad, sucursal uuid.UUID, texto string, limite int) (contrato.BuscarVariantes200JSONResponse, error) {
		t.Helper()
		p := contrato.BuscarVariantesParams{XNegocioId: c.ID, SucursalId: sucursal}
		if texto != "" {
			p.Buscar = &texto
		}
		if limite > 0 {
			p.Limite = &limite
		}
		r, err := c.m.BuscarVariantes(c.como(t, quien), contrato.BuscarVariantesRequestObject{Params: p})
		if err != nil {
			return nil, err
		}
		return r.(contrato.BuscarVariantes200JSONResponse), nil
	}
	nombres := func(lista contrato.BuscarVariantes200JSONResponse) string {
		textos := make([]string, 0, len(lista))
		for _, v := range lista {
			texto := v.Producto
			for _, valor := range v.Valores {
				texto += " " + valor.Atributo + "=" + valor.Valor
			}
			textos = append(textos, texto)
		}
		return strings.Join(textos, "|")
	}

	casos := map[string]struct{ texto, esperado string }{
		"nombre sin acento":            {"CAMARA", "Cámara Talle=17 pulgadas|Cámara Talle=18 pulgadas"},
		"nombre y valor, en desorden":  {"18 camara", "Cámara Talle=18 pulgadas"},
		"el SKU exacto va primero":     {"17", "Zapatilla|Cámara Talle=17 pulgadas"},
		"el SKU, en minúsculas":        {" cam-17 ", "Cámara Talle=17 pulgadas"},
		"el código de barras":          {codigo, "Cámara Talle=17 pulgadas"},
		"falta una palabra":            {"camara roja", ""},
		"sin la archivada":             {"bota", "Bota Talle=41"},
		"sin las de un archivado":      {"viejo", ""},
		"% es un signo, no un comodín": {"%", "Aceite 100% sintético"},
		"_ tampoco es un comodín":      {"c_mara", ""},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			lista, err := buscar(t, c.empleado, c.centro, caso.texto, 0)
			if err != nil {
				t.Fatal(err)
			}
			if lista == nil {
				t.Error("la lista es nil: saldría null")
			}
			if n := nombres(lista); n != caso.esperado {
				t.Errorf("salieron %q, se esperaba %q", n, caso.esperado)
			}
		})
	}

	// Lo que nunca tuvo precio en esta sucursal aparece, pero sin precio.
	lista, err := buscar(t, c.empleado, c.centro, "guantes", 0)
	if err != nil || len(lista) != 1 || lista[0].Precio != nil {
		t.Errorf("sin precio: %+v, %v", lista, err)
	}
	lista, err = buscar(t, c.Dueno, c.centro, "zapatilla", 0)
	if err != nil || lista[0].Precio.String() != "1000" || lista[0].Stock.String() != "3" || lista[0].Categoria != "Cascos" {
		t.Errorf("zapatilla: %+v, %v", lista, err)
	}

	// Sin buscar: lo más vendido acá en 90 días y, después, por nombre.
	vender := func(sucursal uuid.UUID, p contrato.Producto, cantidad, hace string, anulada bool) {
		t.Helper()
		id, v := dbtest.NuevoID(t), p.Variantes[0].Id
		c.base.Ejecutar(t, `INSERT INTO ventas (id, negocio_id, sucursal_id, numero, subtotal, descuento_medio_pago, total, hash_pedido, creado_por, creado_en)
			SELECT $1, $2, $3, count(*) + 1, 100, 0, 100, '', $4, now() - $5::text::interval FROM ventas WHERE negocio_id = $2`, id, c.ID, sucursal, c.DuenoID, hace)
		c.base.Ejecutar(t, `INSERT INTO venta_lineas (id, negocio_id, venta_id, orden, variante_id, producto_id, categoria_id, descripcion, cantidad,
				precio_lista, precio_cobrado, importe, total, alicuota_iva, costo_unitario)
			VALUES ($1, $2, $3, 1, $4, $5, $6, 'x', $7::text::numeric, 100, 100, 100, 100, 0, 1)`,
			dbtest.NuevoID(t), c.ID, id, v, p.Id, p.Categoria.Id, cantidad)
		if anulada {
			c.base.Ejecutar(t, `UPDATE ventas SET anulado_en = now(), anulado_por = $2, motivo_anulacion = 'x' WHERE id = $1`, id, c.DuenoID)
		}
	}
	vender(c.centro, zapatilla, "2", "1 day", false)
	vender(c.centro, guantes, "3", "89 days", false)
	vender(c.centro, conArchivada, "50", "1 day", false) // la archivada
	vender(c.norte, zapatilla, "50", "1 day", false)
	vender(c.centro, zapatilla, "50", "1 day", true)
	vender(c.centro, zapatilla, "50", "91 days", false)
	lista, err = buscar(t, c.empleado, c.centro, "", 4)
	if n := nombres(lista); err != nil || n != "Guantes|Zapatilla|Aceite 100% sintético|Bota Talle=41" {
		t.Errorf("lo más vendido: %q, %v", n, err)
	}

	_, err = buscar(t, c.empleado, c.norte, "", 0)
	c.espera(t, err, "otra_sucursal")
	_, err = buscar(t, c.Dueno, nuevoCatalogo(t).centro, "", 0)
	c.espera(t, err, "no_existe")
}
