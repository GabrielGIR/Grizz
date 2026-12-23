package analisis_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/runtime/types"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

func verDia(ctx context.Context, m *analisis.Manejador, negocioID uuid.UUID, sucursal *uuid.UUID, fecha *types.Date) (contrato.ReporteDia, error) {
	r, err := m.VerReporteDelDia(ctx, contrato.VerReporteDelDiaRequestObject{
		Params: contrato.VerReporteDelDiaParams{XNegocioId: negocioID, SucursalId: sucursal, Fecha: fecha},
	})
	if err != nil {
		return contrato.ReporteDia{}, err
	}
	return contrato.ReporteDia(r.(contrato.VerReporteDelDia200JSONResponse)), nil
}

func TestReporteDelDia(t *testing.T) {
	base, m := montar(t)
	n, otro := abrir(t, base, "2025-01-10"), abrir(t, base, "2025-01-10")
	norte := n.CrearSucursal(t, "Norte")
	_, encargado := n.CrearMiembro(t, "encargado", norte)
	delNorte := auth.ConIdentidad(t.Context(), encargado)
	p := n.CrearProducto(t, "Casco")

	n.vender(t, "2025-03-09 23:59", pagos{"efectivo": "1"}, linea{p, "1", "1", "0", "1"})
	// Con IVA y todo: es la plata que pasó por la caja.
	v := n.vender(t, "2025-03-10 00:00", pagos{"efectivo": "1000", "debito": "210"}, linea{p, "1", "1210", "21", "600"})
	n.vender(t, "2025-03-10 23:59", pagos{"efectivo": "500.50"}, linea{p, "1", "500.50", "0", "1"})
	n.anular(t, n.vender(t, "2025-03-10 12:00", pagos{"efectivo": "9999"}, linea{p, "1", "9999", "0", "1"}))
	n.devolver(t, "2025-03-10 18:00", "transferencia", v, 0, "0.5", "605")
	n.devolver(t, "2025-03-11 00:00", "efectivo", v, 0, "0.1", "100")
	n.venderEn(t, norte, "2025-03-10 15:00", pagos{"credito": "300"}, linea{p, "1", "300", "0", "1"})

	const (
		centro = "2 ventas, 1710.5 - 605 = 1105.5: efectivo 1500.5 - 0 = 1500.5, debito 210 - 0 = 210, transferencia 0 - 605 = -605"
		suya   = "1 ventas, 300 - 0 = 300: credito 300 - 0 = 300"
		todas  = "3 ventas, 2010.5 - 605 = 1405.5: efectivo 1500.5 - 0 = 1500.5, debito 210 - 0 = 210, credito 300 - 0 = 300, transferencia 0 - 605 = -605"
	)
	fecha := dia(t, "2025-03-10")
	for nombre, c := range map[string]struct {
		ctx      context.Context
		sucursal *uuid.UUID
		codigo   string
		reporte  string
	}{
		"el dueño, todas":              {n.ctx, nil, "", todas},
		"el dueño, una":                {n.ctx, &n.sucursal, "", centro},
		"el dueño, la de otro negocio": {n.ctx, &otro.sucursal, "no_existe", ""},
		"el encargado, sin elegir":     {delNorte, nil, "", suya},
		"el encargado, la suya":        {delNorte, &norte, "", suya},
		"el encargado, otra":           {delNorte, &n.sucursal, "otra_sucursal", ""},
		"alguien que no trabaja ahí":   {otro.ctx, nil, "sin_acceso", ""},
	} {
		t.Run(nombre, func(t *testing.T) {
			r, err := verDia(c.ctx, m, n.ID, c.sucursal, &fecha)
			if codigo(err) != c.codigo {
				t.Fatalf("dio %v y se esperaba %q", err, c.codigo)
			}
			if err != nil {
				return
			}
			var medios []string
			for _, x := range r.PorMedio {
				medios = append(medios, fmt.Sprintf("%s %s - %s = %s", x.Medio, x.Vendido, x.Devuelto, x.Neto))
			}
			comparar(t, nombre, fmt.Sprintf("%d ventas, %s - %s = %s: %s", r.Ventas, r.Vendido, r.Devuelto, r.Neto, strings.Join(medios, ", ")), c.reporte)
		})
	}

	// Sin fecha es hoy, y un día sin ventas tiene la lista vacía.
	hoy := time.Now().In(hora(t, "2025-01-01 00:00").Location())
	r, err := verDia(n.ctx, m, n.ID, nil, nil)
	if err != nil || r.Fecha.Format(time.DateOnly) != hoy.Format(time.DateOnly) || r.PorMedio == nil || r.Ventas != 0 || r.SucursalId != nil {
		t.Errorf("sin fecha: %+v, %v", r, err)
	}
	if r, err := verDia(delNorte, m, n.ID, nil, nil); err != nil || r.SucursalId == nil || *r.SucursalId != norte {
		t.Errorf("el encargado tiene que ver de qué sucursal es: %+v, %v", r, err)
	}
	mañana := dia(t, hoy.AddDate(0, 0, 1).Format(time.DateOnly))
	if _, err := verDia(n.ctx, m, n.ID, nil, &mañana); codigo(err) != "fecha_futura" {
		t.Errorf("mañana: %v", err)
	}
}
