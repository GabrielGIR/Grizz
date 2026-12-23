package analisis_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func TestExcel(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	casco := n.CrearProducto(t, "=HYPERLINK(\"http://malo\")")
	base.Ejecutar(t, `UPDATE categorias SET nombre = 'Cascos' WHERE id = $1`, casco.CategoriaID)
	n.vender(t, "2025-03-10 10:00", pagos{"efectivo": "1200", "mercado_pago": "34.56"}, linea{casco, "1", "1234.56", "0", "1000"})
	n.gastar(t, m, "2025-03-31", "500")
	malo := n.gastar(t, m, "2025-03-15", "7777")
	if _, err := anular(n.ctx, m, n.ID, malo.Id, "error"); err != nil {
		t.Fatal(err)
	}
	categoria, err := crearCategoria(n.ctx, m, n.ID, "@Impuestos")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registrar(n.ctx, m, n.ID, contrato.GastoNuevo{
		Id: dbtest.NuevoID(t), Fecha: dia(t, "2025-03-02"), CategoriaId: categoria.Id, Monto: numero("1"), Descripcion: puntero("-1+1"),
	}); err != nil {
		t.Fatal(err)
	}

	r, err := m.DescargarExcel(n.ctx, contrato.DescargarExcelRequestObject{Params: contrato.DescargarExcelParams{XNegocioId: n.ID, Mes: puntero("2025-03")}})
	if err != nil {
		t.Fatal(err)
	}
	respuesta := r.(contrato.DescargarExcel200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse)
	f, err := excelize.OpenReader(respuesta.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if hojas := f.GetSheetList(); !slices.Equal(hojas, []string{"Resumen", "Productos", "Categorías", "Medios de pago", "Gastos"}) {
		t.Errorf("hojas: %q", hojas)
	}
	// crudo es lo que hay guardado en la celda; visto, lo que muestra Excel.
	const numero, texto = "número", "texto"
	for _, c := range []struct{ hoja, celda, tipo, crudo, visto string }{
		{"Resumen", "B1", texto, "Negocio de prueba", "Negocio de prueba"},
		{"Resumen", "B2", texto, "2025-03", "2025-03"},
		{"Resumen", "B3", numero, "45747", "31/03/2025"},
		{"Resumen", "B6", numero, "1234.56", "1,234.56"},
		{"Resumen", "B8", numero, "1000", "1,000.00"},
		{"Resumen", "B9", numero, "501", "501.00"},
		{"Resumen", "B10", numero, "-266.44", "-266.44"},
		{"Resumen", "B11", numero, "-0.216", "-21.6%"},
		{"Productos", "A2", texto, "'=HYPERLINK(\"http://malo\")", "'=HYPERLINK(\"http://malo\")"},
		{"Productos", "B2", numero, "1234.56", "1,234.56"},
		{"Productos", "E2", numero, "0.19", "19.0%"},
		{"Categorías", "A2", texto, "Cascos", "Cascos"},
		{"Medios de pago", "A3", texto, "Mercado Pago", "Mercado Pago"},
		{"Medios de pago", "B3", numero, "34.56", "34.56"},
		{"Gastos", "A2", numero, "45747", "31/03/2025"},
		{"Gastos", "D2", numero, "500", "500.00"},
		{"Gastos", "B3", texto, "'@Impuestos", "'@Impuestos"},
		{"Gastos", "C3", texto, "'-1+1", "'-1+1"},
		{"Gastos", "A4", texto, "", ""}, // el anulado no está
	} {
		tipo, err := f.GetCellType(c.hoja, c.celda)
		if err != nil {
			t.Fatal(err)
		}
		// Una celda sin tipo es un número. Una vacía tampoco tiene.
		esNumero := tipo == excelize.CellTypeUnset
		crudo, _ := f.GetCellValue(c.hoja, c.celda, excelize.Options{RawCellValue: true})
		visto, _ := f.GetCellValue(c.hoja, c.celda)
		if crudo != c.crudo || visto != c.visto || (crudo != "" && esNumero != (c.tipo == numero)) {
			t.Errorf("%s %s: tipo %v, %q, se ve %q; se esperaba %s", c.hoja, c.celda, tipo, crudo, visto, fmt.Sprint(c))
		}
		if formula, _ := f.GetCellFormula(c.hoja, c.celda); formula != "" {
			t.Errorf("%s %s es una fórmula: %s", c.hoja, c.celda, formula)
		}
	}

	if _, err := m.DescargarExcel(n.ctx, contrato.DescargarExcelRequestObject{Params: contrato.DescargarExcelParams{XNegocioId: n.ID, Mes: puntero("2024-12")}}); codigo(err) != "mes_sin_datos" {
		t.Errorf("un mes anterior al primero: %v", err)
	}
}
