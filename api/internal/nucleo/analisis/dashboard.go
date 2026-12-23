package analisis

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errMesFuturo   = problema.Nuevo(http.StatusUnprocessableEntity, "mes_futuro", "ese mes todavía no empezó: elegí uno anterior")
	errMesSinDatos = problema.Nuevo(http.StatusUnprocessableEntity, "mes_sin_datos", "no hay datos de ese mes")
)

// mesesDeSerie es cuántos muestra el gráfico, contando el pedido.
const mesesDeSerie = 6

// mediosPago son los de RN-11, en el orden en que se muestran.
var mediosPago = []contrato.MedioPago{
	contrato.MedioPagoEfectivo, contrato.MedioPagoDebito, contrato.MedioPagoCredito,
	contrato.MedioPagoTransferencia, contrato.MedioPagoMercadoPago, contrato.MedioPagoOtro,
}

// VerDashboard atiende GET /v1/dashboard (CU-18).
func (m *Manejador) VerDashboard(ctx context.Context, r contrato.VerDashboardRequestObject) (contrato.VerDashboardResponseObject, error) {
	expresado := contrato.ExpresadoPesos
	if r.Params.Expresado != nil {
		expresado = contrato.Expresado(*r.Params.Expresado)
	}
	var respuesta contrato.VerDashboard200JSONResponse
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		if expresado != contrato.ExpresadoPesos {
			if err := a.ExigirFuncion(planes.AjusteInflacion); err != nil {
				return err
			}
		}
		mes, err := leerMes(a, r.Params.Mes)
		if err != nil {
			return err
		}
		d, err := m.dashboard(ctx, tx, a, mes, expresado)
		respuesta = contrato.VerDashboard200JSONResponse(d)
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// dashboard calcula el mes de todo el negocio. Suma de una sola vez los seis
// meses de la serie, que incluyen al pedido y al anterior.
func (m *Manejador) dashboard(ctx context.Context, tx pgx.Tx, a acceso.Actor, mes time.Time, expresado contrato.Expresado) (contrato.Dashboard, error) {
	var d contrato.Dashboard
	primero, err := sqlcgen.New(tx).PrimerMes(ctx, sqlcgen.PrimerMesParams{NegocioID: a.NegocioID, Zona: a.Zona.String()})
	if err != nil {
		return d, fmt.Errorf("buscar el primer mes con datos: %w", err)
	}
	enCurso := mesDe(a.Hoy())
	if mes.After(enCurso) {
		return d, errMesFuturo
	}
	if mes.Before(primero) {
		return d, errMesSinDatos.ConDetalle("no hay datos de ese mes: el primero es " + nombreDelMes(primero))
	}
	desde := mes.AddDate(0, 1-mesesDeSerie, 0)
	if desde.Before(primero) {
		desde = primero
	}
	fin := mes.AddDate(0, 1, 0)

	t, err := buscarTasas(ctx, tx, expresado, desde, fin)
	if err != nil {
		return d, err
	}
	s, err := sumar(ctx, tx, a, t, desde, mes, fin)
	if err != nil {
		return d, err
	}

	d = contrato.Dashboard{
		Mes:           nombreDelMes(mes),
		PrimerMes:     nombreDelMes(primero),
		Expresado:     expresado,
		Hasta:         types.Date{Time: fin.AddDate(0, 0, -1)},
		EnCurso:       mes.Equal(enCurso),
		SinCotizacion: s.sinTasa,
		Ipc:           contrato.Ipc{Base: t.base, Pendiente: t.pendientes[nombreDelMes(mes)]},
		Resumen:       s.porMes[nombreDelMes(mes)].resumen(),
		PorMedio:      s.porMedio,
	}
	if d.EnCurso {
		d.Hasta = types.Date{Time: a.Hoy()}
	}
	if anterior := mes.AddDate(0, -1, 0); !anterior.Before(primero) {
		r := s.porMes[nombreDelMes(anterior)].resumen()
		d.Anterior = &r
	}
	for x := desde; x.Before(fin); x = x.AddDate(0, 1, 0) {
		nombre := nombreDelMes(x)
		r := s.porMes[nombre].resumen()
		d.Serie = append(d.Serie, contrato.MesDeSerie{Mes: nombre, Ventas: r.Ventas, Ganancia: r.Ganancia, Pendiente: t.pendientes[nombre]})
	}
	if d.PorProducto, err = filas(ctx, tx, a, s.porProducto, m.Catalogo.NombresDeProductos); err != nil {
		return d, err
	}
	d.PorCategoria, err = filas(ctx, tx, a, s.porCategoria, m.Catalogo.NombresDeCategorias)
	return d, err
}

// sumas es todo lo que muestra el dashboard, ya convertido y sin redondear. Un
// mes sin movimientos no está en el mapa, y leerlo da todo en cero.
type sumas struct {
	porMes       map[contrato.Mes]totales
	porProducto  map[uuid.UUID]totales // solo del mes pedido, igual que los que siguen
	porCategoria map[uuid.UUID]totales
	porMedio     []contrato.MontoPorMedio
	sinTasa      bool // quedó algo sin sumar por no tener cotización
}

func sumar(ctx context.Context, tx pgx.Tx, a acceso.Actor, t tasas, desde, mes, fin time.Time) (sumas, error) {
	s := sumas{
		porMes:       map[contrato.Mes]totales{},
		porProducto:  map[uuid.UUID]totales{},
		porCategoria: map[uuid.UUID]totales{},
	}
	q := sqlcgen.New(tx)
	// Los gastos se buscan por fecha; las ventas y devoluciones, por instante.
	desdeInstante, _ := a.LimitesDelDia(desde)
	mesInstante, _ := a.LimitesDelDia(mes)
	finInstante, _ := a.LimitesDelDia(fin)

	lineas, err := q.SumarLineas(ctx, sqlcgen.SumarLineasParams{
		NegocioID: a.NegocioID, Zona: a.Zona.String(), Desde: desdeInstante, Hasta: finInstante, Dias: t.dias, Tasas: t.valores,
	})
	if err != nil {
		return s, fmt.Errorf("sumar las ventas: %w", err)
	}
	for _, l := range lineas {
		x := totales{ventas: l.Ventas, devoluciones: l.Devoluciones, costo: l.Costo}
		s.porMes[nombreDelMes(l.Mes)] = s.porMes[nombreDelMes(l.Mes)].mas(x)
		if l.Mes.Equal(mes) {
			s.porProducto[l.ProductoID] = s.porProducto[l.ProductoID].mas(x)
			s.porCategoria[l.CategoriaID] = s.porCategoria[l.CategoriaID].mas(x)
		}
		s.sinTasa = s.sinTasa || l.SinTasa
	}

	gastos, err := q.SumarGastos(ctx, sqlcgen.SumarGastosParams{
		NegocioID: a.NegocioID, Desde: desde, Hasta: fin, Dias: t.dias, Tasas: t.valores,
	})
	if err != nil {
		return s, fmt.Errorf("sumar los gastos: %w", err)
	}
	for _, g := range gastos {
		s.porMes[nombreDelMes(g.Mes)] = s.porMes[nombreDelMes(g.Mes)].mas(totales{gastos: g.Gastos})
		s.sinTasa = s.sinTasa || g.SinTasa
	}

	medios, err := q.SumarMedios(ctx, sqlcgen.SumarMediosParams{
		NegocioID: a.NegocioID, Zona: a.Zona.String(), Desde: mesInstante, Hasta: finInstante, Dias: t.dias, Tasas: t.valores,
	})
	if err != nil {
		return s, fmt.Errorf("sumar los medios de pago: %w", err)
	}
	s.porMedio = make([]contrato.MontoPorMedio, 0, len(medios))
	for _, f := range medios {
		s.porMedio = append(s.porMedio, contrato.MontoPorMedio{Medio: contrato.MedioPago(f.Medio), Monto: aCentavos(f.Monto)})
	}
	slices.SortFunc(s.porMedio, func(x, y contrato.MontoPorMedio) int { return ordenDeMedio(x.Medio, y.Medio) })
	return s, nil
}

func ordenDeMedio(a, b contrato.MedioPago) int {
	return slices.Index(mediosPago, a) - slices.Index(mediosPago, b)
}

// filas arma la tabla de productos o de categorías, de mayor a menor venta.
func filas(ctx context.Context, tx pgx.Tx, a acceso.Actor, porID map[uuid.UUID]totales,
	buscarNombres func(context.Context, pgx.Tx, uuid.UUID, []uuid.UUID) (map[uuid.UUID]string, error),
) ([]contrato.FilaMargen, error) {
	nombres, err := buscarNombres(ctx, tx, a.NegocioID, slices.Collect(maps.Keys(porID)))
	if err != nil {
		return nil, err
	}
	tabla := make([]contrato.FilaMargen, 0, len(porID))
	for id, t := range porID {
		tabla = append(tabla, t.fila(id, nombres[id]))
	}
	slices.SortFunc(tabla, func(x, y contrato.FilaMargen) int {
		return cmp.Or(y.Ventas.Cmp(x.Ventas), strings.Compare(x.Nombre, y.Nombre), slices.Compare(x.Id[:], y.Id[:]))
	})
	return tabla, nil
}
