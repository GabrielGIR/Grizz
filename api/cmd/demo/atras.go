package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
)

// Lo que se hace directo en la base, porque desde la app no se puede.

// activarPlan deja el negocio en Pro con dos sucursales hasta el mes que viene.
func (d *demo) activarPlan(ctx context.Context, negocio uuid.UUID) error {
	a := &administracion.Admin{BD: d.bd, Salida: io.Discard, Ahora: d.ahora}
	return a.ActivarPlan(ctx, administracion.Pago{
		NegocioID: negocio, Plan: planes.Pro, Sucursales: 2, Vence: d.ahora.AddDate(0, 1, 0).Format(time.DateOnly),
	})
}

// fechado es un documento y cuándo se quiere que haya pasado.
type fechado struct {
	id     uuid.UUID
	cuando time.Time
}

// correrFechas manda cada documento al día que le tocaba, con sus movimientos de
// stock. Se registraron en ese orden, así que los números y los saldos cierran.
func (d *demo) correrFechas(ctx context.Context, negocio uuid.UUID, inicio time.Time) error {
	for tabla, docs := range d.documentos {
		ids, cuando := make([]uuid.UUID, len(docs)), make([]time.Time, len(docs))
		for i, f := range docs {
			ids[i], cuando[i] = f.id, f.cuando
		}
		// tabla sale de este archivo, nunca de afuera.
		for _, sql := range []string{
			`UPDATE ` + tabla + ` t SET creado_en = v.cuando FROM unnest($1::uuid[], $2::timestamptz[]) v(id, cuando) WHERE t.id = v.id`,
			`UPDATE movimientos_stock t SET creado_en = v.cuando FROM unnest($1::uuid[], $2::timestamptz[]) v(id, cuando) WHERE t.documento_id = v.id`,
		} {
			if _, err := d.bd.Exec(ctx, sql, ids, cuando); err != nil {
				return fmt.Errorf("correr las fechas de %s: %w", tabla, err)
			}
		}
	}
	for _, sql := range []string{
		`UPDATE ventas SET anulado_en = creado_en + interval '20 minutes' WHERE negocio_id = $1 AND anulado_en IS NOT NULL AND $2::timestamptz IS NOT NULL`,
		`UPDATE negocios SET creado_en = $2::timestamptz, prueba_hasta = $2::timestamptz + interval '30 days' WHERE id = $1`,
		`UPDATE sucursales SET creado_en = $2::timestamptz WHERE negocio_id = $1`,
	} {
		if _, err := d.bd.Exec(ctx, sql, negocio, inicio); err != nil {
			return fmt.Errorf("correr las fechas del negocio: %w", err)
		}
	}
	return nil
}

// cargarExternos inventa el dólar de cada día y la inflación de cada mes. La del
// último mes falta, como pasa de verdad hasta que la publica el INDEC. No pisa lo
// que ya haya cargado cmd/datos-externos.
func (d *demo) cargarExternos(ctx context.Context, inicio time.Time) error {
	oficial, blue := 1180.0, 1230.0
	for dia := inicio.AddDate(0, 0, -7); !dia.After(d.ahora); dia = dia.AddDate(0, 0, 1) {
		if dia.Weekday() == time.Saturday || dia.Weekday() == time.Sunday {
			continue
		}
		oficial *= 1 + 0.0009 + d.azar.Float64()*0.001
		blue *= 1 + 0.0004 + d.azar.Float64()*0.003 - 0.0008
		for tipo, venta := range map[string]float64{"oficial": oficial, "blue": blue} {
			v := decimal.NewFromFloat(venta).Round(0)
			_, err := d.bd.Exec(ctx, `INSERT INTO cotizaciones_dolar (fecha, tipo, compra, venta) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
				dia.Format(time.DateOnly), tipo, v.Sub(decimal.NewFromInt(40)), v)
			if err != nil {
				return fmt.Errorf("cargar el dólar: %w", err)
			}
		}
	}
	indice := 9000.0
	mes := primerDia(inicio).AddDate(0, -8, 0)
	for ; mes.Before(primerDia(d.ahora).AddDate(0, -1, 0)); mes = mes.AddDate(0, 1, 0) {
		indice *= 1.018 + d.azar.Float64()*0.01
		_, err := d.bd.Exec(ctx, `INSERT INTO ipc_mensual (mes, indice) VALUES ($1, $2) ON CONFLICT DO NOTHING`, mes.Format(time.DateOnly), decimal.NewFromFloat(indice).Round(4))
		if err != nil {
			return fmt.Errorf("cargar la inflación: %w", err)
		}
	}
	return nil
}

func primerDia(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}
