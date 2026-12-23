package externos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/externos/sqlcgen"
)

// Las dos terminan con el tipo: oficial o blue. La primera da solo el último
// valor; la de respaldo, todo el historial (ADR-0027).
const (
	urlDolar         = "https://dolarapi.com/v1/dolares/"
	urlDolarRespaldo = "https://api.argentinadatos.com/v1/cotizaciones/dolares/"
)

// diasQueSeRevisan es hasta cuándo se busca si faltó algún día.
const diasQueSeRevisan = 7

// zonaArgentina es la del mercado cambiario. No tiene horario de verano.
var zonaArgentina = time.FixedZone("ART", -3*60*60)

// diaArgentino es la fecha de t en Argentina, como medianoche UTC: la misma forma
// en la que pgx lee y escribe una columna date.
func diaArgentino(t time.Time) time.Time {
	anio, mes, dia := t.In(zonaArgentina).Date()
	return time.Date(anio, mes, dia, 0, 0, 0, 0, time.UTC)
}

// cotizacion es la de un día, como la manda el respaldo.
type cotizacion struct {
	Fecha  types.Date      `json:"fecha"`
	Compra decimal.Decimal `json:"compra"`
	Venta  decimal.Decimal `json:"venta"`
}

// dolar guarda la última cotización y, si falta alguno de los últimos días, lo
// completa con el respaldo.
func (t *Tarea) dolar(ctx context.Context, q *sqlcgen.Queries, tipo string) error {
	hoy := diaArgentino(time.Now())
	errPrincipal := t.ultimaCotizacion(ctx, q, tipo, hoy)

	desde := hoy.AddDate(0, 0, 1-diasQueSeRevisan)
	guardados, err := q.ContarDesde(ctx, sqlcgen.ContarDesdeParams{Tipo: tipo, Fecha: desde})
	if err != nil {
		return errors.Join(errPrincipal, fmt.Errorf("dólar %s: buscar si faltan días: %w", tipo, err))
	}
	if guardados >= diasQueSeRevisan {
		return errPrincipal
	}
	return errors.Join(errPrincipal, t.historial(ctx, q, tipo, hoy))
}

func (t *Tarea) ultimaCotizacion(ctx context.Context, q *sqlcgen.Queries, tipo string, hoy time.Time) error {
	var r struct {
		Compra             decimal.Decimal `json:"compra"`
		Venta              decimal.Decimal `json:"venta"`
		FechaActualizacion time.Time       `json:"fechaActualizacion"`
	}
	if err := t.traer(ctx, urlDolar+tipo, &r); err != nil {
		return fmt.Errorf("dólar %s: %w", tipo, err)
	}
	// Se guarda en el día en que cotizó, no en el de hoy: un domingo la fuente
	// sigue devolviendo la del viernes.
	c := cotizacion{Fecha: types.Date{Time: diaArgentino(r.FechaActualizacion)}, Compra: r.Compra, Venta: r.Venta}

	guardada, err := q.UltimaCotizacion(ctx, tipo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("dólar %s: buscar la última guardada: %w", tipo, err)
	}
	if err := c.revisar(cotizacion{Fecha: types.Date{Time: guardada.Fecha}, Venta: guardada.Venta}, hoy); err != nil {
		return fmt.Errorf("dólar %s: %w", tipo, err)
	}
	if c.Fecha.Before(hoy.AddDate(0, 0, -diasQueSeRevisan)) {
		return fmt.Errorf("dólar %s: %s no se actualiza desde el %s", tipo, urlDolar, c.Fecha)
	}
	return guardarCotizaciones(ctx, q, tipo, []cotizacion{c})
}

// historial guarda todos los días que falten. La primera vez carga también los
// anteriores al lanzamiento, que sirven para los gastos con fecha vieja.
func (t *Tarea) historial(ctx context.Context, q *sqlcgen.Queries, tipo string, hoy time.Time) error {
	var lista []cotizacion
	if err := t.traer(ctx, urlDolarRespaldo+tipo, &lista); err != nil {
		return fmt.Errorf("dólar %s, respaldo: %w", tipo, err)
	}
	slices.SortFunc(lista, func(a, b cotizacion) int { return a.Fecha.Compare(b.Fecha.Time) })

	// Un día malo entre miles se saltea: no vale la pena frenar por él.
	var (
		buenas   []cotizacion
		malas    []error
		anterior cotizacion
	)
	for _, c := range lista {
		if err := c.revisar(anterior, hoy); err != nil {
			malas = append(malas, err)
			continue
		}
		buenas = append(buenas, c)
		anterior = c
	}
	if len(buenas) == 0 {
		return fmt.Errorf("dólar %s, respaldo: no trajo ninguna cotización que sirva", tipo)
	}
	if len(malas) > 0 {
		slog.WarnContext(ctx, "datos externos: hay días malos en el historial", "tipo", tipo, "cuantos", len(malas), "primero", malas[0])
	}
	return guardarCotizaciones(ctx, q, tipo, buenas)
}

// revisar rechaza lo que no puede ser una cotización. Lo guardado no se corrige y
// lo ven todos los negocios: es mejor un día sin dato que uno malo.
//
// anterior puede estar vacía. Si es de hace mucho no se compara: en ese tiempo el
// dólar sí pudo cambiar tanto.
func (c cotizacion) revisar(anterior cotizacion, hoy time.Time) error {
	malo := ""
	switch {
	case !c.Compra.IsPositive() || !c.Venta.IsPositive():
		malo = "no es positiva"
	case c.Compra.GreaterThan(c.Venta):
		malo = "se compra más caro de lo que se vende"
	case c.Fecha.After(hoy):
		malo = "es de un día que no llegó"
	case c.Fecha.Before(anterior.Fecha.AddDate(0, 1, 0)) && salta(anterior.Venta, c.Venta):
		malo = "está muy lejos de la anterior, " + anterior.Venta.String()
	default:
		return nil
	}
	return fmt.Errorf("la cotización del %s (compra %s, venta %s) %s", c.Fecha, c.Compra, c.Venta, malo)
}

func guardarCotizaciones(ctx context.Context, q *sqlcgen.Queries, tipo string, lista []cotizacion) error {
	p := sqlcgen.GuardarCotizacionesParams{Tipo: tipo}
	for _, c := range lista {
		p.Fechas = append(p.Fechas, c.Fecha.Time)
		p.Compras = append(p.Compras, c.Compra)
		p.Ventas = append(p.Ventas, c.Venta)
	}
	nuevas, err := q.GuardarCotizaciones(ctx, p)
	if err != nil {
		return fmt.Errorf("dólar %s: guardar: %w", tipo, err)
	}
	slog.InfoContext(ctx, "datos externos: dólar al día", "tipo", tipo, "nuevas", nuevas)
	return nil
}
