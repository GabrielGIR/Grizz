package inventario_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

func (d deposito) pedirCompras(t *testing.T, quien auth.Identidad, p contrato.ListarComprasParams) ([]contrato.CompraResumen, *string, error) {
	t.Helper()
	p.XNegocioId = d.ID
	r, err := d.m.ListarCompras(auth.ConIdentidad(t.Context(), quien), contrato.ListarComprasRequestObject{Params: p})
	if err != nil {
		return nil, nil, err
	}
	pagina := r.(contrato.ListarCompras200JSONResponse)
	return pagina.Items, pagina.Siguiente, nil
}

func (d deposito) pedirStock(t *testing.T, quien auth.Identidad, p contrato.ListarStockParams) ([]contrato.StockItem, *string, error) {
	t.Helper()
	p.XNegocioId = d.ID
	r, err := d.m.ListarStock(auth.ConIdentidad(t.Context(), quien), contrato.ListarStockRequestObject{Params: p})
	if err != nil {
		return nil, nil, err
	}
	pagina := r.(contrato.ListarStock200JSONResponse)
	return pagina.Items, pagina.Siguiente, nil
}

// descripciones pide todas las páginas, de a dos.
func (d deposito) descripciones(t *testing.T, quien auth.Identidad, p contrato.ListarStockParams) []string {
	t.Helper()
	return recorrerPaginas(t, func(despues *string) ([]string, *string, error) {
		dos := 2
		p.Limite, p.Despues = &dos, despues
		items, siguiente, err := d.pedirStock(t, quien, p)
		descripciones := []string{}
		for _, i := range items {
			descripciones = append(descripciones, i.Descripcion)
		}
		return descripciones, siguiente, err
	})
}

func TestListarStock(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	d.compraHecha(t, d.centro, comprado(d.m2, "3", "1000"))
	d.compraHecha(t, d.norte, comprado(d.m2, "8", "4000"))
	d.PonerPrecio(t, d.centro, d.m2, "2500")
	d.PonerPrecio(t, d.norte, d.l, "9999")
	d.base.Ejecutar(t, `UPDATE variantes SET sku = 'CAS-M', codigo_barras = '7790001' WHERE id = $1`, d.m2)
	cupula := d.CrearProducto(t, "Cúpula 100%")
	d.CrearProducto(t, "zapatilla")
	// Dos productos con el mismo nombre: los desempata el ID.
	d.CrearProducto(t, "Bujía")
	d.CrearProducto(t, "bujía")
	archivado := d.CrearProducto(t, "Archivado")
	d.base.Ejecutar(t, `UPDATE productos SET archivado_en = now() WHERE id = $1`, archivado.ID)
	d.base.Ejecutar(t, `UPDATE variantes SET archivado_en = now() WHERE id = $1`, d.s)

	items, siguiente, err := d.pedirStock(t, d.Dueno, contrato.ListarStockParams{SucursalId: d.centro})
	if err != nil || siguiente != nil {
		t.Fatalf("listar: %v, %v", siguiente, err)
	}
	i := slices.IndexFunc(items, func(i contrato.StockItem) bool { return i.VarianteId == d.m2 })
	if i < 0 {
		t.Fatal("falta el casco M")
	}
	m := items[i]
	if m.Cantidad.String() != "3" || m.Precio == nil || m.Precio.String() != "2500" || m.CostoPromedio == nil || m.CostoPromedio.String() != "1000" ||
		*m.Sku != "CAS-M" || *m.CodigoBarras != "7790001" || m.Unidad != contrato.UnidadUnidad || m.Minimo != nil || m.Categoria == "" {
		t.Errorf("el casco M es %+v", m)
	}
	// El L nunca tuvo stock acá, y su precio es de otra sucursal.
	if l := items[i-1]; l.VarianteId != d.l || !l.Cantidad.IsZero() || l.Precio != nil {
		t.Errorf("el casco L es %+v", l)
	}

	todos := []string{"bujía", "bujía", "Casco · L", "Casco · M", "Cúpula 100%", "zapatilla"}
	hay := d.descripciones(t, d.empleado, contrato.ListarStockParams{SucursalId: d.centro})
	hay[slices.Index(hay, "Bujía")] = "bujía" // cuál va primero depende del ID
	exigirLista(t, "todo, de a dos", hay, todos...)

	for _, c := range []struct {
		buscar   string
		esperado []string
	}{
		{"CUPULA", []string{"Cúpula 100%"}},
		{"cás", []string{"Casco · L", "Casco · M"}},
		{"m casco", []string{"Casco · M"}},
		{"  ", todos},
		{"cas-m", []string{"Casco · M"}},
		{"77900", []string{"Casco · M"}},
		{"100%", []string{"Cúpula 100%"}},
		{"%", []string{"Cúpula 100%"}},
		{"c_sco", []string{}},
		{`\`, []string{}},
		{"casco azul", []string{}},
		{"archivado", []string{}},
	} {
		hay := d.descripciones(t, d.Dueno, contrato.ListarStockParams{SucursalId: d.centro, Buscar: &c.buscar})
		if i := slices.Index(hay, "Bujía"); i >= 0 {
			hay[i] = "bujía"
		}
		exigirLista(t, "buscar "+c.buscar, hay, c.esperado...)
	}
	exigirLista(t, "por categoría",
		d.descripciones(t, d.Dueno, contrato.ListarStockParams{SucursalId: d.centro, CategoriaId: &cupula.CategoriaID}), "Cúpula 100%")

	for nombre, quien := range map[string]auth.Identidad{"un encargado": d.encargado, "un empleado": d.empleado} {
		items, _, err := d.pedirStock(t, quien, contrato.ListarStockParams{SucursalId: d.centro})
		if err != nil || len(items) != 6 {
			t.Fatalf("%s: %d, %v", nombre, len(items), err)
		}
		exigirSinCostos(t, nombre, items)
		_, _, err = d.pedirStock(t, quien, contrato.ListarStockParams{SucursalId: d.norte})
		exigirProblema(t, nombre+" en otra sucursal", err, "otra_sucursal")
	}
	_, _, err = d.pedirStock(t, ajeno.Dueno, contrato.ListarStockParams{SucursalId: d.centro})
	exigirProblema(t, "alguien de otro negocio", err, "sin_acceso")
	_, _, err = d.pedirStock(t, d.Dueno, contrato.ListarStockParams{SucursalId: ajeno.centro})
	exigirProblema(t, "la sucursal de otro negocio", err, "no_existe")
	deOtraLista := "eyJjIjoiMTIiLCJpIjoiMDE5MzRmMTAtMDAwMC03MDAwLTgwMDAtMDAwMDAwMDAwMDAwIn0"
	_, _, err = d.pedirStock(t, d.Dueno, contrato.ListarStockParams{SucursalId: d.centro, Despues: &deOtraLista})
	exigirProblema(t, "un cursor de otra lista", err, "cursor_invalido")

	d.Vencer(t, 1)
	if _, _, err := d.pedirStock(t, d.Dueno, contrato.ListarStockParams{SucursalId: d.centro}); err != nil {
		t.Errorf("con la cuenta vencida: %v", err)
	}
	d.RevisarStock(t)
}

// Las alertas: lo que está por debajo del mínimo de esa sucursal (RN-24, CU-21).
func TestAlertasDeStock(t *testing.T) {
	d := nuevoDeposito(t)
	d.compraHecha(t, d.centro, comprado(d.s, "2", "10"), comprado(d.m2, "3", "10"), comprado(d.l, "1", "10"))
	d.compraHecha(t, d.norte, comprado(d.l, "1", "10"))
	d.base.Ejecutar(t, `UPDATE stock SET minimo = 3 WHERE negocio_id = $1 AND sucursal_id = $2 AND variante_id <> $3`, d.ID, d.centro, d.l)
	nunca := d.CrearProducto(t, "Guante").Variantes[0]
	d.base.Ejecutar(t, `INSERT INTO stock (negocio_id, sucursal_id, variante_id, minimo) VALUES ($1, $2, $3, 1)`, d.ID, d.centro, nunca)

	si := true
	alertas := contrato.ListarStockParams{SucursalId: d.centro, BajoMinimo: &si}
	// El S tiene 2 de 3; el M está justo en el mínimo; el L no tiene mínimo.
	exigirLista(t, "el dueño", d.descripciones(t, d.Dueno, alertas), "Casco · S", "Guante")
	exigirLista(t, "el encargado", d.descripciones(t, d.encargado, alertas), "Casco · S", "Guante")
	exigirLista(t, "en norte no hay mínimos", d.descripciones(t, d.encargadoNorte, contrato.ListarStockParams{SucursalId: d.norte, BajoMinimo: &si}))
	_, _, err := d.pedirStock(t, d.empleado, alertas)
	exigirProblema(t, "un empleado", err, "rol_no_permitido")

	d.Contratar(t, "basico", 1)
	_, _, err = d.pedirStock(t, d.Dueno, alertas)
	exigirProblema(t, "con el plan Básico", err, "funcion_no_incluida")
	if _, _, err := d.pedirStock(t, d.Dueno, contrato.ListarStockParams{SucursalId: d.centro}); err != nil {
		t.Errorf("el listado común con el plan Básico: %v", err)
	}
	d.RevisarStock(t)
}

func TestListarMovimientos(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	compra := d.compraHecha(t, d.centro, comprado(d.s, "10", "1000"), comprado(d.l, "7", "1"))
	d.compraHecha(t, d.norte, comprado(d.s, "50", "1"))
	if err := d.vender(t.Context(), d.centro, "4", d.s); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.ajustar(t.Context(), d.encargado, d.nuevoAjuste(t, d.centro, d.s, "2", "")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, d.centro, d.norte, "5", d.s)); err != nil {
		t.Fatal(err)
	}

	pedir := func(quien auth.Identidad, p contrato.ListarMovimientosParams) ([]contrato.Movimiento, *string, error) {
		p.XNegocioId = d.ID
		r, err := d.m.ListarMovimientos(auth.ConIdentidad(t.Context(), quien), contrato.ListarMovimientosRequestObject{Params: p})
		if err != nil {
			return nil, nil, err
		}
		pagina := r.(contrato.ListarMovimientos200JSONResponse)
		return pagina.Items, pagina.Siguiente, nil
	}
	// El saldo de cada uno es el mismo, sea cual sea el tamaño de la página.
	for _, limite := range []int{1, 2, 3, 50} {
		hay := recorrerPaginas(t, func(despues *string) ([]string, *string, error) {
			items, siguiente, err := pedir(d.Dueno, contrato.ListarMovimientosParams{SucursalId: d.centro, VarianteId: d.s, Limite: &limite, Despues: despues})
			filas := []string{}
			for _, i := range items {
				filas = append(filas, string(i.Tipo)+" "+i.Cantidad.String()+" quedan "+i.Saldo.String()+" a "+i.CostoUnitario.String())
			}
			return filas, siguiente, err
		})
		exigirLista(t, "los movimientos", hay,
			"transferencia_salida -5 quedan 3 a 1000", "ajuste 2 quedan 8 a 1000", "venta -4 quedan 6 a 1000", "compra 10 quedan 10 a 1000")
	}

	items, _, err := pedir(d.encargado, contrato.ListarMovimientosParams{SucursalId: d.centro, VarianteId: d.s})
	if err != nil || len(items) != 4 || items[3].DocumentoId != compra.Id || items[3].Usuario != "Persona de prueba" {
		t.Fatalf("el encargado: %+v, %v", items, err)
	}
	exigirSinCostos(t, "el encargado", items)

	// Sin movimientos, la lista sale vacía y no null.
	r, err := d.m.ListarMovimientos(auth.ConIdentidad(t.Context(), d.Dueno), contrato.ListarMovimientosRequestObject{
		Params: contrato.ListarMovimientosParams{XNegocioId: d.ID, SucursalId: d.centro, VarianteId: d.m2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if texto, _ := json.Marshal(r); string(texto) != `{"items":[],"siguiente":null}` {
		t.Errorf("sin movimientos: %s", texto)
	}

	deOtraLista := "eyJjIjoic3RvY2siLCJpIjoiMDE5MzRmMTAtMDAwMC03MDAwLTgwMDAtMDAwMDAwMDAwMDAwIn0"
	for _, c := range []struct {
		nombre             string
		quien              auth.Identidad
		sucursal, variante uuid.UUID
		despues            *string
		codigo             string
	}{
		{"un empleado", d.empleado, d.centro, d.s, nil, "rol_no_permitido"},
		{"un encargado en otra sucursal", d.encargado, d.norte, d.s, nil, "otra_sucursal"},
		{"alguien de otro negocio", ajeno.Dueno, d.centro, d.s, nil, "sin_acceso"},
		{"una sucursal de otro negocio", d.Dueno, ajeno.centro, d.s, nil, "no_existe"},
		{"una variante de otro negocio", d.Dueno, d.centro, ajeno.s, nil, "no_existe"},
		{"un cursor de otra lista", d.Dueno, d.centro, d.s, &deOtraLista, "cursor_invalido"},
	} {
		_, _, err := pedir(c.quien, contrato.ListarMovimientosParams{SucursalId: c.sucursal, VarianteId: c.variante, Despues: c.despues})
		exigirProblema(t, c.nombre, err, c.codigo)
	}
	d.RevisarStock(t)
}

func TestListarCompras(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	quien, exEncargado := d.CrearMiembro(t, "encargado", d.centro)
	var hechas []uuid.UUID
	for i := range 5 {
		sucursal := []uuid.UUID{d.centro, d.norte}[i%2]
		hechas = append(hechas, d.compraHecha(t, sucursal, comprado(d.s, "1", "10")).Id)
	}
	suya, _, err := d.comprar(t.Context(), exEncargado, d.nuevaCompra(t, d.centro, comprado(d.s, "1", "10")))
	if err != nil {
		t.Fatal(err)
	}
	hechas = append(hechas, suya.Id)
	// Cargadas en el mismo instante: el ID las desempata.
	d.base.Ejecutar(t, `UPDATE compras SET creado_en = now() WHERE negocio_id = $1`, d.ID)
	d.base.Ejecutar(t, `UPDATE usuarios SET nombre = 'Ana' WHERE id = $1`, quien)
	d.base.Ejecutar(t, `UPDATE membresias SET baja_en = now() WHERE usuario_id = $1`, quien)

	recorrer := func(quien auth.Identidad, sucursalID *uuid.UUID) []uuid.UUID {
		return recorrerPaginas(t, func(despues *string) ([]uuid.UUID, *string, error) {
			dos := 2
			items, siguiente, err := d.pedirCompras(t, quien, contrato.ListarComprasParams{SucursalId: sucursalID, Limite: &dos, Despues: despues})
			ids := []uuid.UUID{}
			for _, i := range items {
				ids = append(ids, i.Id)
			}
			return ids, siguiente, err
		})
	}
	exigirLista(t, "el dueño, todas", recorrer(d.Dueno, nil), hechas[5], hechas[4], hechas[3], hechas[2], hechas[1], hechas[0])
	exigirLista(t, "el dueño, las de norte", recorrer(d.Dueno, &d.norte), hechas[3], hechas[1])
	exigirLista(t, "el encargado, las suyas", recorrer(d.encargado, nil), hechas[5], hechas[4], hechas[2], hechas[0])
	exigirLista(t, "otro negocio", recorrer(d.Dueno, &ajeno.centro))

	items, _, err := d.pedirCompras(t, d.Dueno, contrato.ListarComprasParams{})
	if err != nil || items[0].Usuario != "Ana" || items[0].Numero != "0001-00000004" || items[0].Total.String() != "10" || items[0].Proveedor != nil {
		t.Errorf("la última es %+v, %v", items[0], err)
	}
	_, _, err = d.pedirCompras(t, d.empleado, contrato.ListarComprasParams{})
	exigirProblema(t, "un empleado", err, "rol_no_permitido")
	_, _, err = d.pedirCompras(t, d.encargado, contrato.ListarComprasParams{SucursalId: &d.norte})
	exigirProblema(t, "un encargado, otra sucursal", err, "otra_sucursal")
	_, _, err = d.pedirCompras(t, exEncargado, contrato.ListarComprasParams{})
	exigirProblema(t, "quien ya no trabaja ahí", err, "sin_acceso")
	_, _, err = d.pedirCompras(t, ajeno.Dueno, contrato.ListarComprasParams{})
	exigirProblema(t, "alguien de otro negocio", err, "sin_acceso")
	d.RevisarStock(t)
}
