package analisis

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
)

// DescargarExcel atiende GET /v1/reportes/excel: el dashboard del mes en pesos,
// con el detalle de los gastos (CU-23).
func (m *Manejador) DescargarExcel(ctx context.Context, r contrato.DescargarExcelRequestObject) (contrato.DescargarExcelResponseObject, error) {
	var (
		negocio   string
		dashboard contrato.Dashboard
		gastos    []contrato.Gasto
	)
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		if err := a.ExigirFuncion(planes.ExportarExcel); err != nil {
			return err
		}
		mes, err := leerMes(a, r.Params.Mes)
		if err != nil {
			return err
		}
		negocio = a.NombreNegocio
		if dashboard, err = m.dashboard(ctx, tx, a, mes, contrato.ExpresadoPesos); err != nil {
			return err
		}
		gastos, err = gastosDelMes(ctx, tx, a, mes)
		return err
	})
	if err != nil {
		return nil, err
	}

	archivo, err := armarExcel([]hoja{
		hojaResumen(negocio, dashboard),
		hojaMargen("Productos", "Producto", dashboard.PorProducto),
		hojaMargen("Categorías", "Categoría", dashboard.PorCategoria),
		hojaMedios(dashboard.PorMedio),
		hojaGastos(gastos),
	})
	if err != nil {
		return nil, fmt.Errorf("armar el Excel: %w", err)
	}
	return contrato.DescargarExcel200ApplicationvndOpenxmlformatsOfficedocumentSpreadsheetmlSheetResponse{
		Body: archivo, ContentLength: int64(archivo.Len()),
	}, nil
}

// hoja es una pestaña del Excel. El tipo de cada valor decide cómo se ve: ver
// escribirCelda.
type hoja struct {
	nombre string
	filas  [][]any
}

// titulo es una celda en negrita.
type titulo string

func hojaResumen(negocio string, d contrato.Dashboard) hoja {
	return hoja{"Resumen", [][]any{
		{titulo("Negocio"), negocio},
		{titulo("Mes"), d.Mes},
		{titulo("Hasta"), d.Hasta.Time},
		{},
		{titulo("Concepto"), titulo("Monto")},
		{"Ventas", d.Resumen.Ventas},
		{"Devoluciones", d.Resumen.Devoluciones},
		{"Costo de lo vendido", d.Resumen.Costo},
		{"Gastos", d.Resumen.Gastos},
		{"Ganancia", d.Resumen.Ganancia},
		{"Margen", d.Resumen.Margen},
	}}
}

func hojaMargen(nombre, columna string, filas []contrato.FilaMargen) hoja {
	h := hoja{nombre, [][]any{{titulo(columna), titulo("Ventas netas"), titulo("Costo"), titulo("Ganancia bruta"), titulo("Margen")}}}
	for _, f := range filas {
		h.filas = append(h.filas, []any{f.Nombre, f.Ventas, f.Costo, f.Ganancia, f.Margen})
	}
	return h
}

func hojaMedios(medios []contrato.MontoPorMedio) hoja {
	nombres := map[contrato.MedioPago]string{
		contrato.MedioPagoEfectivo: "Efectivo", contrato.MedioPagoDebito: "Débito", contrato.MedioPagoCredito: "Crédito",
		contrato.MedioPagoTransferencia: "Transferencia", contrato.MedioPagoMercadoPago: "Mercado Pago", contrato.MedioPagoOtro: "Otro",
	}
	h := hoja{"Medios de pago", [][]any{{titulo("Medio"), titulo("Monto neto")}}}
	for _, m := range medios {
		h.filas = append(h.filas, []any{nombres[m.Medio], m.Monto})
	}
	return h
}

// hojaGastos no lleva los anulados: quien sume la columna tiene que llegar al
// total del resumen.
func hojaGastos(gastos []contrato.Gasto) hoja {
	h := hoja{"Gastos", [][]any{{titulo("Fecha"), titulo("Categoría"), titulo("Descripción"), titulo("Monto"), titulo("Cargado por")}}}
	for _, g := range gastos {
		if g.AnuladoEn == nil {
			h.filas = append(h.filas, []any{g.Fecha.Time, g.Categoria.Nombre, g.Descripcion, g.Monto, g.Usuario})
		}
	}
	return h
}

func armarExcel(hojas []hoja) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	e, err := crearEstilos(f)
	if err != nil {
		return nil, err
	}
	for _, h := range hojas {
		if _, err := f.NewSheet(h.nombre); err != nil {
			return nil, err
		}
		if err := f.SetColWidth(h.nombre, "A", "E", 22); err != nil {
			return nil, err
		}
		for i, fila := range h.filas {
			for j, valor := range fila {
				celda, err := excelize.CoordinatesToCellName(j+1, i+1)
				if err != nil {
					return nil, err
				}
				if err := escribirCelda(f, e, h.nombre, celda, valor); err != nil {
					return nil, err
				}
			}
		}
	}
	// Un archivo nuevo ya trae una hoja, que no es de las nuestras.
	if err := f.DeleteSheet("Sheet1"); err != nil {
		return nil, err
	}
	return f.WriteToBuffer()
}

type estilos struct{ titulo, monto, margen, fecha int }

func crearEstilos(f *excelize.File) (e estilos, err error) {
	if e.titulo, err = f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}}); err != nil {
		return e, err
	}
	for formato, estilo := range map[string]*int{"#,##0.00": &e.monto, "0.0%": &e.margen, "dd/mm/yyyy": &e.fecha} {
		if *estilo, err = f.NewStyle(&excelize.Style{CustomNumFmt: &formato}); err != nil {
			return e, err
		}
	}
	return e, nil
}

func escribirCelda(f *excelize.File, e estilos, hoja, celda string, valor any) error {
	estilo := 0
	var err error
	switch v := valor.(type) {
	case titulo:
		estilo, err = e.titulo, f.SetCellStr(hoja, celda, string(v))
	case string:
		err = f.SetCellStr(hoja, celda, sinFormula(v))
	case time.Time:
		estilo, err = e.fecha, f.SetCellValue(hoja, celda, v)
	// SetCellDefault guarda los dígitos como un número, sin pasar por un float.
	case decimal.Decimal:
		estilo, err = e.monto, f.SetCellDefault(hoja, celda, v.String())
	case *decimal.Decimal: // un margen, o nada si no hubo ventas
		if v == nil {
			return nil
		}
		estilo, err = e.margen, f.SetCellDefault(hoja, celda, v.Div(cien).String())
	default:
		return fmt.Errorf("no se sabe escribir un %T", valor)
	}
	if err != nil {
		return err
	}
	return f.SetCellStyle(hoja, celda, celda, estilo)
}

// sinFormula le pone un ' adelante al texto que Excel podría ejecutar como una
// fórmula. El nombre de un producto lo escribe cualquiera (CU-23).
func sinFormula(texto string) string {
	if texto != "" && strings.ContainsRune("=+-@\t\r", rune(texto[0])) {
		return "'" + texto
	}
	return texto
}
