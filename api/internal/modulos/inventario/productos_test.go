package inventario_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

// unProducto es uno sin atributos, a $1000.
func unProducto(categoria uuid.UUID, nombre string) contrato.ProductoNuevo {
	return contrato.ProductoNuevo{
		Nombre: nombre, CategoriaId: categoria, Unidad: "unidad", Atributos: []string{},
		Variantes: []contrato.VarianteNueva{{Valores: []string{}, Precio: numeroDePrueba("1000")}},
	}
}

// conTalles es uno con una variante por talle, a $1000.
func conTalles(categoria uuid.UUID, nombre string, talles ...string) contrato.ProductoNuevo {
	p := unProducto(categoria, nombre)
	p.Atributos, p.Variantes = []string{"Talle"}, nil
	for _, t := range talles {
		p.Variantes = append(p.Variantes, contrato.VarianteNueva{Valores: []string{t}, Precio: numeroDePrueba("1000")})
	}
	return p
}

func TestCrearProducto(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos := c.crearCategoria(t, "Cascos")
	archivada := c.CrearSucursal(t, "Cerrada")
	c.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, archivada)

	sku, vacio, descripcion, alicuota := " CAS-M-N ", "  ", " Compatible con CB190 ", contrato.AlicuotaIvaN105
	producto, err := c.crearProducto(t, c.Dueno, contrato.ProductoNuevo{
		Nombre: " Casco integral ", CategoriaId: cascos, Unidad: "unidad", Descripcion: &descripcion, AlicuotaIva: &alicuota,
		Atributos: []string{" Talle ", "Color"},
		Variantes: []contrato.VarianteNueva{
			{Valores: []string{" M ", "Negro"}, Sku: &sku, CodigoBarras: &vacio, Precio: numeroDePrueba("82800")},
			{Valores: []string{"L", "Negro"}, Sku: &vacio, Precio: numeroDePrueba("83000.50")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if producto.Nombre != "Casco integral" || producto.Descripcion != "Compatible con CB190" || producto.AlicuotaIva != "10.5" ||
		producto.Categoria.Nombre != "Cascos" || strings.Join(producto.Atributos, ",") != "Talle,Color" || producto.Archivado {
		t.Errorf("el producto quedó %+v", producto)
	}
	if len(producto.Variantes) != 2 {
		t.Fatalf("tiene %d variantes", len(producto.Variantes))
	}
	m, l := producto.Variantes[0], producto.Variantes[1]
	if strings.Join(m.Valores, ",") != "M,Negro" || m.Sku == nil || *m.Sku != "CAS-M-N" || m.CodigoBarras != nil || l.Sku != nil {
		t.Errorf("la primera variante quedó %+v", m)
	}
	// El dueño le pone precio en todas las sucursales abiertas (RN-12).
	if len(l.Sucursales) != 2 || l.Sucursales[0].SucursalId != c.centro || l.Sucursales[1].Precio.String() != "83000.5" || !l.Sucursales[1].Stock.IsZero() {
		t.Errorf("la segunda variante en las sucursales: %+v", l.Sucursales)
	}
	if precio := c.precioEn(t, archivada, l.Id); precio != "" {
		t.Errorf("le puso precio %s en una sucursal archivada", precio)
	}

	// El encargado, solo en la suya.
	producto, err = c.crearProducto(t, c.encargado, unProducto(cascos, "Guantes"))
	if err != nil {
		t.Fatal(err)
	}
	if v := producto.Variantes[0]; c.precioEn(t, c.centro, v.Id) != "1000.00" || c.precioEn(t, c.norte, v.Id) != "" {
		t.Error("el encargado puso precios que no son de su sucursal, o no puso el suyo")
	}
	if producto.AlicuotaIva != "21" {
		t.Errorf("sin indicar la alícuota quedó %s", producto.AlicuotaIva)
	}
}

func TestCrearProductoRechazado(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos := c.crearCategoria(t, "Cascos")
	ajena := nuevoCatalogo(t).crearCategoria(t, "De otro negocio")
	conCodigos := func(nombre, sku, codigo string) contrato.ProductoNuevo {
		p := unProducto(cascos, nombre)
		p.Variantes[0].Sku, p.Variantes[0].CodigoBarras = &sku, &codigo
		return p
	}
	if _, err := c.crearProducto(t, c.Dueno, conCodigos("El primero", "SKU-1", "779001")); err != nil {
		t.Fatal(err)
	}

	atributosRepetidos := conTalles(cascos, "x", "M")
	atributosRepetidos.Atributos = []string{"Talle", "TALLE "}
	atributosRepetidos.Variantes[0].Valores = []string{"M", "L"}
	faltaUnValor := conTalles(cascos, "x", "M")
	faltaUnValor.Atributos = []string{"Talle", "Color"}
	sinAtributos := unProducto(cascos, "x")
	sinAtributos.Variantes = append(sinAtributos.Variantes, sinAtributos.Variantes[0])
	skuDosVeces := conTalles(cascos, "x", "M", "L")
	sku := "SKU-9"
	skuDosVeces.Variantes[0].Sku, skuDosVeces.Variantes[1].Sku = &sku, &sku

	casos := map[string]struct {
		quien   auth.Identidad
		pedido  contrato.ProductoNuevo
		codigo  string
		detalle string // tiene que decir cuál
	}{
		"empleado":                           {c.empleado, unProducto(cascos, "x"), "rol_no_permitido", ""},
		"atributos repetidos":                {c.Dueno, atributosRepetidos, "atributos_repetidos", ""},
		"falta un valor":                     {c.Dueno, faltaUnValor, "otra_cantidad_de_valores", ""},
		"combinación repetida":               {c.Dueno, conTalles(cascos, "x", "M", " m"), "combinacion_repetida", "m"},
		"dos variantes sin atributos":        {c.Dueno, sinAtributos, "una_sola_variante", ""},
		"SKU de otro":                        {c.Dueno, conCodigos("x", " SKU-1 ", ""), "sku_repetido", "SKU-1"},
		"código de barras de otro":           {c.encargado, conCodigos("x", "", "779001"), "codigo_barras_repetido", "779001"},
		"SKU dos veces en el pedido":         {c.Dueno, skuDosVeces, "sku_repetido", "SKU-9"},
		"categoría que no existe":            {c.Dueno, unProducto(uuid.New(), "x"), "no_existe", ""},
		"categoría de otro negocio":          {c.Dueno, unProducto(ajena, "x"), "no_existe", ""},
		"SKU igual al código de otro, anda":  {c.Dueno, conCodigos("y", "779001", "SKU-1"), "", ""},
		"mismo nombre que otro, también":     {c.Dueno, unProducto(cascos, "El primero"), "", ""},
		"sin códigos no se repiten entre sí": {c.Dueno, conCodigos("z", "", ""), "", ""},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			_, err := c.crearProducto(t, caso.quien, caso.pedido)
			if p := c.espera(t, err, caso.codigo); p != nil && !strings.Contains(p.Detalle, caso.detalle) {
				t.Errorf("no dice cuál: %q", p.Detalle)
			}
		})
	}
	if quedaron := c.base.Valor(t, `SELECT count(*) FROM productos WHERE negocio_id = $1 AND nombre = 'x'`, c.ID); quedaron != "0" {
		t.Errorf("quedaron %s productos rechazados", quedaron)
	}
	c.Vencer(t, 1)
	_, err := c.crearProducto(t, c.Dueno, unProducto(cascos, "x"))
	c.espera(t, err, "solo_lectura")
}

// Ningún costo sale hacia un encargado o un empleado, en ninguna respuesta.
func TestProductoSegunQuienMira(t *testing.T) {
	c := nuevoCatalogo(t)
	p := c.CrearProducto(t, "Casco", "M")
	c.PonerPrecio(t, c.centro, p.Variantes[0], "100")
	c.PonerPrecio(t, c.norte, p.Variantes[0], "200")
	c.CargarStock(t, c.centro, p.Variantes[0], "7", "51.1234")

	visto, err := c.verProducto(t, c.Dueno, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s := visto.Variantes[0].Sucursales; len(s) != 2 || s[0].CostoPromedio.String() != "51.1234" || s[0].Stock.String() != "7" || s[1].Precio.String() != "200" {
		t.Errorf("el dueño ve %+v", s)
	}
	for _, quien := range []auth.Identidad{c.encargado, c.empleado} {
		visto, err := c.verProducto(t, quien, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if s := visto.Variantes[0].Sucursales; len(s) != 1 || s[0].SucursalId != c.centro || s[0].Precio.String() != "100" {
			t.Errorf("en su sucursal ve %+v", s)
		}
		if texto, _ := json.Marshal(visto); strings.Contains(string(texto), "costo") || strings.Contains(string(texto), "51.1234") {
			t.Errorf("le llega el costo: %s", texto)
		}
	}
	otro := nuevoCatalogo(t)
	_, err = otro.verProducto(t, otro.Dueno, p.ID)
	c.espera(t, err, "no_existe")
	_, err = c.verProducto(t, otro.Dueno, p.ID)
	c.espera(t, err, "sin_acceso")
	// Mirar se puede siempre.
	c.Vencer(t, 1)
	_, err = c.verProducto(t, c.Dueno, p.ID)
	c.espera(t, err, "")
}

func TestCambiarProducto(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos, guantes := c.crearCategoria(t, "Cascos"), c.crearCategoria(t, "Guantes")
	deTodas, err := c.crearProducto(t, c.Dueno, conTalles(cascos, "De todas", "M", "L"))
	c.espera(t, err, "")
	deCentro, err := c.crearProducto(t, c.encargado, conTalles(cascos, "De centro", "M"))
	c.espera(t, err, "")

	nombre, igual, descripcion, alicuota, si, no := "Otro nombre", " De todas ", "nueva", contrato.AlicuotaIvaN0, true, false
	medida, dos, ninguno := []string{" Medida "}, []string{"Talle", "Color"}, []string{}
	casos := []struct {
		nombre string
		quien  auth.Identidad
		id     uuid.UUID
		cambio contrato.ProductoCambios
		codigo string
	}{
		{"empleado", c.empleado, deCentro.Id, contrato.ProductoCambios{Descripcion: &descripcion}, "rol_no_permitido"},
		{"no existe", c.Dueno, uuid.New(), contrato.ProductoCambios{Descripcion: &descripcion}, "no_existe"},
		{"encargado, lo que puede en uno de todas", c.encargado, deTodas.Id,
			contrato.ProductoCambios{Nombre: &igual, Descripcion: &descripcion, AlicuotaIva: &alicuota, CategoriaId: &guantes, Archivado: &no}, ""},
		{"encargado, renombrar uno de todas", c.encargado, deTodas.Id, contrato.ProductoCambios{Nombre: &nombre}, "vendido_en_otra_sucursal"},
		{"encargado, renombrar sus atributos", c.encargado, deTodas.Id, contrato.ProductoCambios{Atributos: &medida}, "vendido_en_otra_sucursal"},
		{"encargado, archivar uno de todas", c.encargado, deTodas.Id, contrato.ProductoCambios{Archivado: &si}, "vendido_en_otra_sucursal"},
		{"encargado, renombrar el suyo", c.encargado, deCentro.Id, contrato.ProductoCambios{Nombre: &nombre, Atributos: &medida}, ""},
		{"encargado de otra sucursal", c.encargadoDos, deCentro.Id, contrato.ProductoCambios{Nombre: &nombre, Archivado: &si}, "vendido_en_otra_sucursal"},
		{"dueño, otra cantidad de atributos", c.Dueno, deTodas.Id, contrato.ProductoCambios{Atributos: &dos}, "otra_cantidad_de_atributos"},
		{"dueño, sacar los atributos", c.Dueno, deTodas.Id, contrato.ProductoCambios{Atributos: &ninguno}, "otra_cantidad_de_atributos"},
		{"dueño, renombrar", c.Dueno, deTodas.Id, contrato.ProductoCambios{Nombre: &nombre, Atributos: &medida}, ""},
		{"encargado, archivar el suyo", c.encargado, deCentro.Id, contrato.ProductoCambios{Archivado: &si}, ""},
		{"y volverlo a abrir", c.encargado, deCentro.Id, contrato.ProductoCambios{Archivado: &no}, ""},
	}
	// En orden: cada uno parte de cómo quedó el anterior.
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			_, err := c.cambiarProducto(t, caso.quien, caso.id, caso.cambio)
			c.espera(t, err, caso.codigo)
		})
	}
	final, err := c.verProducto(t, c.Dueno, deTodas.Id)
	if err != nil || final.Nombre != nombre || final.Descripcion != "nueva" || final.AlicuotaIva != "0" ||
		final.Categoria.Id != guantes || final.Atributos[0] != "Medida" || len(final.Variantes) != 2 {
		t.Errorf("quedó %+v, %v", final, err)
	}
}

func TestArchivarProductoConStock(t *testing.T) {
	c := nuevoCatalogo(t)
	p := c.CrearProducto(t, "Casco", "M", "L")
	c.CargarStock(t, c.norte, p.Variantes[1], "1", "10")
	si := true
	_, err := c.cambiarProducto(t, c.Dueno, p.ID, contrato.ProductoCambios{Archivado: &si})
	c.espera(t, err, "todavia_hay_stock")
	c.base.Ejecutar(t, `UPDATE stock SET cantidad = 0 WHERE negocio_id = $1`, c.ID)
	producto, err := c.cambiarProducto(t, c.Dueno, p.ID, contrato.ProductoCambios{Archivado: &si})
	if err != nil || !producto.Archivado {
		t.Errorf("sin stock: %v, %v", producto.Archivado, err)
	}
}

// Si justo está entrando mercadería, archivar la espera y ve que hay stock.
func TestArchivarMientrasEntraStock(t *testing.T) {
	c := nuevoCatalogo(t)
	p := c.CrearProducto(t, "Casco", "M", "L")
	c.base.Ejecutar(t, `INSERT INTO stock (negocio_id, sucursal_id, variante_id) VALUES ($1, $2, $3)`, c.ID, c.centro, p.Variantes[0])
	compra, err := c.base.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = compra.Rollback(context.Background()) }()
	if _, err := compra.Exec(t.Context(), `UPDATE stock SET cantidad = 5 WHERE variante_id = $1`, p.Variantes[0]); err != nil {
		t.Fatal(err)
	}

	si := true
	var espera sync.WaitGroup
	var fallas [2]error
	espera.Go(func() { _, fallas[0] = c.cambiarProducto(t, c.Dueno, p.ID, contrato.ProductoCambios{Archivado: &si}) })
	espera.Go(func() {
		_, fallas[1] = c.cambiarVariante(t, c.Dueno, p.Variantes[0], contrato.VarianteCambios{Archivada: &si})
	})
	time.Sleep(200 * time.Millisecond) // para que lleguen antes de que la compra termine
	if err := compra.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	espera.Wait()
	c.espera(t, fallas[0], "todavia_hay_stock")
	c.espera(t, fallas[1], "todavia_hay_stock")
}

func TestListarProductos(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos, aceites := c.crearCategoria(t, "Cascos"), c.crearCategoria(t, "Aceites")
	crear := func(p contrato.ProductoNuevo) contrato.Producto {
		t.Helper()
		creado, err := c.crearProducto(t, c.Dueno, p)
		if err != nil {
			t.Fatal(err)
		}
		return creado
	}
	sku, codigo := "ACE_10W40", "7790001"
	aceite := unProducto(aceites, "aceite 100% sintético")
	aceite.Variantes[0].Sku, aceite.Variantes[0].CodigoBarras = &sku, &codigo
	idAceite := crear(aceite)
	camara := crear(conTalles(cascos, "Cámara", "17", "18", "21"))
	crear(unProducto(cascos, "casco Abierto"))
	crear(unProducto(cascos, "Casco abierto"))
	archivado := crear(unProducto(cascos, "Viejo"))
	si := true
	if _, err := c.cambiarProducto(t, c.Dueno, archivado.Id, contrato.ProductoCambios{Archivado: &si}); err != nil {
		t.Fatal(err)
	}
	// La variante archivada no cuenta para los precios.
	c.PonerPrecio(t, c.centro, camara.Variantes[0].Id, "1")
	c.PonerPrecio(t, c.centro, camara.Variantes[2].Id, "2500.50")
	c.CargarStock(t, c.centro, camara.Variantes[1].Id, "3", "10")
	c.CargarStock(t, c.centro, camara.Variantes[2].Id, "4.5", "10")
	if _, err := c.cambiarVariante(t, c.Dueno, camara.Variantes[0].Id, contrato.VarianteCambios{Archivada: &si}); err != nil {
		t.Fatal(err)
	}

	listar := func(t *testing.T, quien auth.Identidad, p contrato.ListarProductosParams) (contrato.ListarProductos200JSONResponse, error) {
		t.Helper()
		p.XNegocioId = c.ID
		if p.SucursalId == uuid.Nil {
			p.SucursalId = c.centro
		}
		r, err := c.m.ListarProductos(c.como(t, quien), contrato.ListarProductosRequestObject{Params: p})
		if err != nil {
			return contrato.ListarProductos200JSONResponse{}, err
		}
		return r.(contrato.ListarProductos200JSONResponse), nil
	}

	buscar := func(texto string) contrato.ListarProductosParams {
		return contrato.ListarProductosParams{Buscar: &texto}
	}
	casos := map[string]struct {
		pedido  contrato.ListarProductosParams
		nombres string
	}{
		"todos, por nombre":         {contrato.ListarProductosParams{}, "aceite 100% sintético|casco Abierto|Casco abierto|Cámara"},
		"sin acentos":               {buscar("CAMARA"), "Cámara"},
		"con acentos de más":        {buscar("cascó"), "casco Abierto|Casco abierto"},
		"dos palabras":              {buscar("abierto casco"), "casco Abierto|Casco abierto"},
		"por SKU":                   {buscar("ace_10"), "aceite 100% sintético"},
		"por código":                {buscar("90001"), "aceite 100% sintético"},
		"% no es un comodín":        {buscar("100%"), "aceite 100% sintético"},
		"% solo busca el signo":     {buscar("%"), "aceite 100% sintético"},
		"_ tampoco es un comodín":   {buscar("c_sco"), ""},
		"ni la barra":               {buscar(`\`), ""},
		"por categoría":             {contrato.ListarProductosParams{CategoriaId: &aceites}, "aceite 100% sintético"},
		"los archivados":            {contrato.ListarProductosParams{Archivados: &si}, "Viejo"},
		"solo espacios es sin nada": {buscar("  "), "aceite 100% sintético|casco Abierto|Casco abierto|Cámara"},
	}
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			r, err := listar(t, c.empleado, caso.pedido)
			if err != nil {
				t.Fatal(err)
			}
			if r.Items == nil {
				t.Error("la lista es nil: saldría null")
			}
			var nombres []string
			for _, p := range r.Items {
				nombres = append(nombres, p.Nombre)
			}
			if juntos := strings.Join(nombres, "|"); juntos != caso.nombres {
				t.Errorf("salieron %q, se esperaba %q", juntos, caso.nombres)
			}
		})
	}

	r, err := listar(t, c.empleado, buscar("camara"))
	if err != nil {
		t.Fatal(err)
	}
	if p := r.Items[0]; p.Variantes != 2 || p.Stock.String() != "7.5" || p.PrecioDesde.String() != "1000" || p.PrecioHasta.String() != "2500.5" || p.Categoria.Nombre != "Cascos" {
		t.Errorf("el resumen quedó %+v", p)
	}
	c.base.Ejecutar(t, `DELETE FROM precios WHERE variante_id = $1`, idAceite.Variantes[0].Id)
	r, err = listar(t, c.Dueno, buscar("aceite"))
	if err != nil || r.Items[0].PrecioDesde != nil || r.Items[0].PrecioHasta != nil {
		t.Errorf("sin precio: %+v, %v", r.Items, err)
	}

	// De a uno: dos nombres iguales en minúsculas no se repiten ni se saltean.
	var recorridos []string
	uno := 1
	pedido := contrato.ListarProductosParams{Limite: &uno}
	for range 10 {
		r, err := listar(t, c.Dueno, pedido)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Items {
			recorridos = append(recorridos, p.Nombre)
		}
		if pedido.Despues = r.Siguiente; r.Siguiente == nil {
			break
		}
	}
	if len(recorridos) != 4 {
		t.Errorf("de a uno salieron %v", recorridos)
	}

	_, err = listar(t, c.empleado, contrato.ListarProductosParams{SucursalId: c.norte})
	c.espera(t, err, "otra_sucursal")
	_, err = listar(t, c.Dueno, contrato.ListarProductosParams{SucursalId: uuid.New()})
	c.espera(t, err, "no_existe")
	malo := "no es un cursor"
	_, err = listar(t, c.Dueno, contrato.ListarProductosParams{Despues: &malo})
	c.espera(t, err, "cursor_invalido")
}
