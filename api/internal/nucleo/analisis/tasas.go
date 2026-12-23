package analisis

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis/sqlcgen"
)

// tasas dice por cuánto se multiplica lo de cada día para expresarlo en la
// unidad pedida. Un día que no está no se puede convertir.
type tasas struct {
	dias    []time.Time
	valores []decimal.Decimal // en el mismo orden que dias

	// Solo en pesos reales: el mes al que se llevan los montos, y los que no
	// tienen IPC y quedan sin ajustar.
	base       *contrato.Mes
	pendientes map[contrato.Mes]bool
}

var uno = decimal.NewFromInt(1)

// decimalesDeTasa alcanza para que el error no llegue nunca al centavo.
const decimalesDeTasa = 20

// buscarTasas arma las de todos los días desde uno hasta otro, sin incluir el último.
func buscarTasas(ctx context.Context, tx pgx.Tx, en contrato.Expresado, desde, hasta time.Time) (tasas, error) {
	q := sqlcgen.New(tx)
	switch en {
	case contrato.ExpresadoReales:
		indices, err := q.IndicesDePrecios(ctx, desde)
		if err != nil {
			return tasas{}, fmt.Errorf("buscar el IPC: %w", err)
		}
		return enReales(indices, desde, hasta), nil
	case contrato.ExpresadoOficial, contrato.ExpresadoBlue:
		cotizaciones, err := q.Cotizaciones(ctx, sqlcgen.CotizacionesParams{Tipo: string(en), Desde: desde, Hasta: hasta})
		if err != nil {
			return tasas{}, fmt.Errorf("buscar las cotizaciones: %w", err)
		}
		return enDolares(cotizaciones, desde, hasta), nil
	}
	return porDia(desde, hasta, func(time.Time) (decimal.Decimal, bool) { return uno, true }), nil
}

// enReales lleva los montos de cada mes a pesos del último con IPC publicado
// (RN-21). Los índices vienen por mes, en orden.
func enReales(indices []sqlcgen.IpcMensual, desde, hasta time.Time) tasas {
	porMes := make(map[contrato.Mes]decimal.Decimal, len(indices))
	for _, i := range indices {
		porMes[nombreDelMes(i.Mes)] = i.Indice
	}
	pendientes := map[contrato.Mes]bool{}
	t := porDia(desde, hasta, func(dia time.Time) (decimal.Decimal, bool) {
		mes := nombreDelMes(dia)
		indice, publicado := porMes[mes]
		if !publicado {
			pendientes[mes] = true
			return uno, true
		}
		return indices[len(indices)-1].Indice.DivRound(indice, decimalesDeTasa), true
	})
	t.pendientes = pendientes
	if len(indices) > 0 {
		base := nombreDelMes(indices[len(indices)-1].Mes)
		t.base = &base
	}
	return t
}

// enDolares usa la cotización de cada día o, si ese día no hubo, la última
// anterior (RN-22). Las cotizaciones vienen por fecha, en orden.
func enDolares(cotizaciones []sqlcgen.CotizacionesRow, desde, hasta time.Time) tasas {
	vistas := 0
	return porDia(desde, hasta, func(dia time.Time) (decimal.Decimal, bool) {
		for vistas < len(cotizaciones) && !cotizaciones[vistas].Fecha.After(dia) {
			vistas++
		}
		if vistas == 0 {
			return decimal.Zero, false
		}
		return uno.DivRound(cotizaciones[vistas-1].Venta, decimalesDeTasa), true
	})
}

func porDia(desde, hasta time.Time, tasa func(dia time.Time) (valor decimal.Decimal, hay bool)) tasas {
	var t tasas
	for dia := desde; dia.Before(hasta); dia = dia.AddDate(0, 0, 1) {
		if valor, hay := tasa(dia); hay {
			t.dias = append(t.dias, dia)
			t.valores = append(t.valores, valor)
		}
	}
	return t
}
