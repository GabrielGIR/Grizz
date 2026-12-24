package inventario_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

func TestRegistrarAjuste(t *testing.T) {
	d := nuevoDeposito(t)
	d.compraHecha(t, d.centro, comprado(d.s, "10", "1000"))
	d.compraHecha(t, d.centro, comprado(d.s, "10", "2000"))

	pedido := d.nuevoAjuste(t, d.centro, d.s, "-3", "")
	detalle := "se mojaron"
	pedido.Motivo, pedido.Detalle = contrato.MotivoAjusteMerma, &detalle
	doc, nuevo, err := d.ajustar(t.Context(), d.encargado, pedido)
	if err != nil || !nuevo {
		t.Fatalf("nuevo = %v, %v", nuevo, err)
	}
	if doc.Descripcion != "Casco · S" || doc.Cantidad.String() != "-3" || doc.Motivo != contrato.MotivoAjusteMerma || doc.Detalle != detalle ||
		doc.Sucursal.Nombre != "Centro" || doc.Usuario != "Persona de prueba" {
		t.Errorf("el ajuste es %+v", doc)
	}
	d.stockEs(t, d.centro, d.s, "17.000 a 1500.0000")

	// Uno positivo entra al promedio: no lo cambia (CU-09).
	if _, _, err := d.ajustar(t.Context(), d.encargado, d.nuevoAjuste(t, d.centro, d.s, "5", "")); err != nil {
		t.Fatal(err)
	}
	d.stockEs(t, d.centro, d.s, "22.000 a 1500.0000")

	// Vacío, pero con un costo anterior: entra a ese.
	for _, cantidad := range []string{"-22", "1"} {
		if _, _, err := d.ajustar(t.Context(), d.encargado, d.nuevoAjuste(t, d.centro, d.s, cantidad, "")); err != nil {
			t.Fatal(err)
		}
	}
	d.stockEs(t, d.centro, d.s, "1.000 a 1500.0000")

	// Nunca tuvo costo: el dueño lo indica.
	if _, _, err := d.ajustar(t.Context(), d.Dueno, d.nuevoAjuste(t, d.centro, d.l, "4", "800.5")); err != nil {
		t.Fatal(err)
	}
	d.stockEs(t, d.centro, d.l, "4.000 a 800.5000")

	costos := d.base.Valor(t, `SELECT string_agg(costo_unitario::text, ' ' ORDER BY id) FROM ajustes WHERE negocio_id = $1`, d.ID)
	if costos != "1500.0000 1500.0000 1500.0000 1500.0000 800.5000" {
		t.Errorf("los ajustes guardaron %s", costos)
	}
	d.RevisarStock(t)
}

func TestRegistrarAjusteRechazos(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	d.compraHecha(t, d.centro, comprado(d.s, "2", "1000"))
	vacio := d.CrearProducto(t, "Guante").Variantes[0]
	anulada := d.compraHecha(t, d.centro, comprado(vacio, "1", "500"))
	if _, err := d.anular(t.Context(), d.Dueno, anulada.Id); err != nil {
		t.Fatal(err)
	}
	viejo := d.CrearProducto(t, "Viejo").Variantes[0]
	d.CargarStock(t, d.centro, viejo, "3", "100")
	d.base.Ejecutar(t, `UPDATE variantes SET archivado_en = now() WHERE id = $1`, viejo)

	for _, c := range []struct {
		nombre                 string
		quien                  auth.Identidad
		sucursal, variante     uuid.UUID
		cantidad, costo, falla string
	}{
		{"un empleado", d.empleado, d.centro, d.s, "1", "", "rol_no_permitido"},
		{"un encargado en otra sucursal", d.encargado, d.norte, d.s, "1", "", "otra_sucursal"},
		{"alguien de otro negocio", ajeno.Dueno, d.centro, d.s, "1", "", "sin_acceso"},
		{"en una sucursal de otro negocio", d.Dueno, ajeno.centro, d.s, "1", "", "no_existe"},
		{"una variante de otro negocio", d.Dueno, d.centro, ajeno.s, "1", "10", "no_existe"},
		{"cero", d.Dueno, d.centro, d.s, "0", "", "cantidad_en_cero"},
		{"medio casco", d.Dueno, d.centro, d.s, "-0.5", "", "cantidad_con_decimales"},
		{"sacar más de lo que hay", d.Dueno, d.centro, d.s, "-3", "", "sin_stock"},
		{"sacar de donde nunca hubo", d.Dueno, d.norte, d.s, "-1", "", "sin_stock"},
		{"un encargado que indica el costo", d.encargado, d.centro, d.l, "1", "10", "costo_solo_dueno"},
		{"un encargado, sin costo anterior", d.encargado, d.centro, d.l, "1", "", "ajuste_sin_costo"},
		{"el dueño, sin costo anterior y sin indicarlo", d.Dueno, d.centro, d.l, "1", "", "falta_costo"},
		{"tuvo costo, pero se anuló la compra", d.encargado, d.centro, vacio, "1", "", "ajuste_sin_costo"},
		{"con costo cuando ya hay", d.Dueno, d.centro, d.s, "1", "10", "costo_de_mas"},
		{"con costo al sacar", d.Dueno, d.centro, d.s, "-1", "1000", "costo_de_mas"},
		{"sumar a algo archivado", d.Dueno, d.centro, viejo, "1", "", "variante_archivada"},
	} {
		_, _, err := d.ajustar(t.Context(), c.quien, d.nuevoAjuste(t, c.sucursal, c.variante, c.cantidad, c.costo))
		exigirProblema(t, c.nombre, err, c.falla)
	}
	if ajustes := d.base.Valor(t, `SELECT count(*) FROM ajustes WHERE negocio_id = $1`, d.ID); ajustes != "0" {
		t.Errorf("quedaron %s ajustes", ajustes)
	}

	// Lo archivado se puede llevar a cero, para poder cerrar la sucursal.
	if _, _, err := d.ajustar(t.Context(), d.Dueno, d.nuevoAjuste(t, d.centro, viejo, "-3", "")); err != nil {
		t.Errorf("vaciar algo archivado: %v", err)
	}
	d.Vencer(t, 1)
	_, _, err := d.ajustar(t.Context(), d.Dueno, d.nuevoAjuste(t, d.centro, d.s, "1", ""))
	exigirProblema(t, "con la cuenta vencida", err, "solo_lectura")
	d.stockEs(t, d.centro, d.s, "2.000 a 1000.0000")
	d.RevisarStock(t)
}

// Contaron 25 cuando la app mostraba 28, pero mientras contaban se vendieron 3: no
// falta nada, y restar 3 dejaría 22.
func TestContarMientrasSeVende(t *testing.T) {
	d := nuevoDeposito(t)
	d.CargarStock(t, d.centro, d.s, "28", "1000")
	visto := decimalDe("28")
	conteo := d.nuevoAjuste(t, d.centro, d.s, "-3", "")
	conteo.StockVisto = &visto
	if err := d.vender(t.Context(), d.centro, "3", d.s); err != nil {
		t.Fatal(err)
	}
	_, _, err := d.ajustar(t.Context(), d.encargado, conteo)
	exigirProblema(t, "con el stock de antes", err, "stock_cambio")
	if !strings.Contains(err.Error(), "de 28 a 25") {
		t.Errorf("no dice qué cambió: %v", err)
	}
	d.stockEs(t, d.centro, d.s, "25.000 a 1000.0000")

	visto = decimalDe("25")
	if _, _, err := d.ajustar(t.Context(), d.encargado, conteo); err != nil {
		t.Errorf("con el stock de ahora: %v", err)
	}
	d.stockEs(t, d.centro, d.s, "22.000 a 1000.0000")
}

// El primer pedido deja un costo y el reintento lo encuentra: igual tiene que
// recibir el ajuste, no el error de que sobra el costo.
func TestReintentarUnAjuste(t *testing.T) {
	d := nuevoDeposito(t)
	for _, variante := range []uuid.UUID{d.s, d.m2, d.l} {
		pedido := d.nuevoAjuste(t, d.centro, variante, "2", "300")
		var espera sync.WaitGroup
		nuevos := make([]bool, 4)
		for i := range nuevos {
			d := d
			d.m = otroManejador(t, d.base)
			espera.Go(func() {
				doc, nuevo, err := d.ajustar(t.Context(), d.Dueno, pedido)
				if err != nil || doc.Id != pedido.Id {
					t.Errorf("a la vez: %+v, %v", doc, err)
				}
				nuevos[i] = nuevo
			})
		}
		espera.Wait()
		exigirUnoNuevo(t, nuevos)
		d.stockEs(t, d.centro, variante, "2.000 a 300.0000")
	}
	d.RevisarStock(t)
}

// Dos ajustes distintos con el primer costo de una variante, a la vez: el segundo
// se rechaza, porque ya hay uno.
func TestDosPrimerosCostosALaVez(t *testing.T) {
	d := nuevoDeposito(t)
	errores := make([]error, 2)
	var espera sync.WaitGroup
	for i, costo := range []string{"100", "900"} {
		pedido := d.nuevoAjuste(t, d.centro, d.s, "1", costo)
		espera.Go(func() { _, _, errores[i] = d.ajustar(t.Context(), d.Dueno, pedido) })
	}
	espera.Wait()
	if resultado := codigoDelProblema(errores[0]) + codigoDelProblema(errores[1]); resultado != "costo_de_mas" {
		t.Errorf("dieron %q", resultado)
	}
	d.RevisarStock(t)
}

func TestListarAjustes(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	d.CargarStock(t, d.centro, d.s, "100", "10")
	d.CargarStock(t, d.norte, d.s, "100", "10")
	var hechos []uuid.UUID
	for i := range 5 {
		sucursal := []uuid.UUID{d.centro, d.norte}[i%2]
		doc, _, err := d.ajustar(t.Context(), d.Dueno, d.nuevoAjuste(t, sucursal, d.s, "-1", ""))
		if err != nil {
			t.Fatal(err)
		}
		hechos = append(hechos, doc.Id)
	}

	listar := func(quien auth.Identidad, p contrato.ListarAjustesParams) ([]uuid.UUID, *string, error) {
		p.XNegocioId = d.ID
		r, err := d.m.ListarAjustes(auth.ConIdentidad(t.Context(), quien), contrato.ListarAjustesRequestObject{Params: p})
		if err != nil {
			return nil, nil, err
		}
		pagina := r.(contrato.ListarAjustes200JSONResponse)
		exigirSinCostos(t, "los ajustes", pagina)
		ids := []uuid.UUID{}
		for _, a := range pagina.Items {
			ids = append(ids, a.Id)
		}
		return ids, pagina.Siguiente, nil
	}
	recorrer := func(quien auth.Identidad, sucursalID *uuid.UUID) []uuid.UUID {
		return recorrerPaginas(t, func(despues *string) ([]uuid.UUID, *string, error) {
			dos := 2
			return listar(quien, contrato.ListarAjustesParams{SucursalId: sucursalID, Limite: &dos, Despues: despues})
		})
	}
	exigirLista(t, "el dueño, todos", recorrer(d.Dueno, nil), hechos[4], hechos[3], hechos[2], hechos[1], hechos[0])
	exigirLista(t, "el dueño, los de norte", recorrer(d.Dueno, &d.norte), hechos[3], hechos[1])
	exigirLista(t, "el encargado, los suyos", recorrer(d.encargado, nil), hechos[4], hechos[2], hechos[0])
	exigirLista(t, "otro negocio", recorrer(d.Dueno, &ajeno.centro))

	_, _, err := listar(d.empleado, contrato.ListarAjustesParams{})
	exigirProblema(t, "un empleado", err, "rol_no_permitido")
	_, _, err = listar(d.encargado, contrato.ListarAjustesParams{SucursalId: &d.norte})
	exigirProblema(t, "un encargado, otra sucursal", err, "otra_sucursal")
	_, _, err = listar(ajeno.Dueno, contrato.ListarAjustesParams{})
	exigirProblema(t, "alguien de otro negocio", err, "sin_acceso")
	deOtraLista := "eyJjIjoic3RvY2siLCJpIjoiMDE5MzRmMTAtMDAwMC03MDAwLTgwMDAtMDAwMDAwMDAwMDAwIn0"
	_, _, err = listar(d.Dueno, contrato.ListarAjustesParams{Despues: &deOtraLista})
	exigirProblema(t, "un cursor de otra lista", err, "cursor_invalido")

	d.Vencer(t, 1)
	if ids, _, err := listar(d.Dueno, contrato.ListarAjustesParams{}); err != nil || len(ids) != 5 {
		t.Errorf("con la cuenta vencida: %d ajustes, %v", len(ids), err)
	}
}
