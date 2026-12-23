package analisis

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var errDiaFuturo = problema.Nuevo(http.StatusUnprocessableEntity, "fecha_futura", "ese día todavía no empezó: elegí hoy o uno anterior")

// VerReporteDelDia atiende GET /v1/reportes/dia (CU-19). Lo ve también el
// encargado, así que no lleva ningún costo.
func (m *Manejador) VerReporteDelDia(ctx context.Context, r contrato.VerReporteDelDiaRequestObject) (contrato.VerReporteDelDiaResponseObject, error) {
	var reporte contrato.VerReporteDelDia200JSONResponse
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno, acceso.Encargado); err != nil {
			return err
		}
		sucursalID, err := a.FiltroSucursal(r.Params.SucursalId)
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		if sucursalID != nil {
			existe, err := q.ExisteSucursal(ctx, sqlcgen.ExisteSucursalParams{NegocioID: a.NegocioID, ID: *sucursalID})
			if err != nil {
				return fmt.Errorf("buscar la sucursal: %w", err)
			}
			if !existe {
				return acceso.ErrNoExiste
			}
		}
		fecha := a.Hoy()
		if r.Params.Fecha != nil {
			fecha = r.Params.Fecha.Time
		}
		if fecha.After(a.Hoy()) {
			return errDiaFuturo
		}

		desde, hasta := a.LimitesDelDia(fecha)
		ventas, err := q.ContarVentas(ctx, sqlcgen.ContarVentasParams{NegocioID: a.NegocioID, SucursalID: sucursalID, Desde: desde, Hasta: hasta})
		if err != nil {
			return fmt.Errorf("contar las ventas del día: %w", err)
		}
		medios, err := q.MediosDelDia(ctx, sqlcgen.MediosDelDiaParams{NegocioID: a.NegocioID, SucursalID: sucursalID, Desde: desde, Hasta: hasta})
		if err != nil {
			return fmt.Errorf("sumar los medios de pago del día: %w", err)
		}

		reporte = contrato.VerReporteDelDia200JSONResponse{
			Fecha:      types.Date{Time: fecha},
			SucursalId: sucursalID,
			Ventas:     int(ventas),
			PorMedio:   make([]contrato.MedioDelDia, 0, len(medios)),
		}
		for _, f := range medios {
			reporte.Vendido = reporte.Vendido.Add(f.Vendido)
			reporte.Devuelto = reporte.Devuelto.Add(f.Devuelto)
			reporte.PorMedio = append(reporte.PorMedio, contrato.MedioDelDia{
				Medio: contrato.MedioPago(f.Medio), Vendido: f.Vendido, Devuelto: f.Devuelto, Neto: f.Vendido.Sub(f.Devuelto),
			})
		}
		reporte.Neto = reporte.Vendido.Sub(reporte.Devuelto)
		slices.SortFunc(reporte.PorMedio, func(x, y contrato.MedioDelDia) int { return ordenDeMedio(x.Medio, y.Medio) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reporte, nil
}
