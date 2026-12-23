package exportacion

import (
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// TestMedir mide cuánto tarda y cuánto pesa exportar un negocio con esas líneas de
// venta, a dos por venta. No controla nada: es para comparar con los límites de
// Lambda (25 s y 6 MB). Corre solo si se lo piden:
//
//	GRIZZ_MEDIR=1 go test -v -run TestMedir ./internal/exportacion
func TestMedir(t *testing.T) {
	if os.Getenv("GRIZZ_MEDIR") == "" {
		t.Skip("solo con GRIZZ_MEDIR=1")
	}
	base := dbtest.Nueva(t)
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	g := &acceso.Guardia{BD: bd}

	for _, lineas := range []int{10_000, 30_000, 100_000} {
		n := conVentas(t, base, lineas)
		var pesa contador
		inicio := time.Now()
		err := g.Leer(auth.ConIdentidad(t.Context(), n.Dueno), n.ID, func(tx pgx.Tx, a acceso.Actor) error {
			return escribirZip(t.Context(), tx, &pesa, a)
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%d líneas de venta: %d ms, %.1f MB", lineas, time.Since(inicio).Milliseconds(), float64(pesa)/1e6)
	}
}

// contador es un destino que solo cuenta los bytes, sin el tope de la descarga.
type contador int64

func (c *contador) Write(p []byte) (int, error) {
	*c += contador(len(p))
	return len(p), nil
}

// conVentas crea un negocio con 1.000 variantes y esas líneas vendidas en un año,
// cada una con su movimiento de stock.
func conVentas(t *testing.T, base *dbtest.Base, lineas int) dbtest.Negocio {
	t.Helper()
	n := base.CrearNegocio(t)
	sucursal := n.CrearSucursal(t, "Centro")
	producto := n.CrearProducto(t, "Remera de algodón")

	// Un UUID v7 como los de Go: los primeros 48 bits son la hora.
	base.Ejecutar(t, `CREATE OR REPLACE FUNCTION pg_temp_v7(momento timestamptz) RETURNS uuid LANGUAGE sql VOLATILE AS $$
		SELECT encode(substring(int8send((extract(epoch FROM momento) * 1000)::bigint) FROM 3)
			|| substring(uuid_send(gen_random_uuid()) FROM 7), 'hex')::uuid $$`)
	base.Ejecutar(t, `INSERT INTO variantes (id, negocio_id, producto_id, valores, sku, creado_por)
		SELECT pg_temp_v7(now()), $1, $2, ARRAY['T' || i], 'SKU-' || i, $3 FROM generate_series(1, 1000) i`, n.ID, producto.ID, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO ventas (id, negocio_id, sucursal_id, numero, subtotal, descuento_medio_pago, total, hash_pedido, creado_por, creado_en)
		SELECT pg_temp_v7(cuando), $1, $2, i, monto, 0, monto, '\x01', $3, cuando
		FROM generate_series(1, $4::int / 2) i,
			LATERAL (SELECT now() - make_interval(secs => 31536000 * (1 - i / ($4::int / 2.0))) AS cuando,
				(1000 + floor(random() * 900) * 100)::numeric(14, 2) AS monto) m`, n.ID, sucursal, n.DuenoID, lineas)
	base.Ejecutar(t, `INSERT INTO venta_pagos (negocio_id, venta_id, medio, monto)
		SELECT negocio_id, id, (ARRAY['efectivo', 'debito', 'mercado_pago'])[1 + numero % 3], total FROM ventas WHERE negocio_id = $1`, n.ID)
	base.Ejecutar(t, `ANALYZE`) // sin esto, Postgres cree que las tablas siguen vacías y elige mal cómo cruzarlas
	base.Ejecutar(t, `WITH v AS (SELECT array_agg(id) AS ids FROM variantes WHERE negocio_id = $1)
		INSERT INTO venta_lineas (id, negocio_id, venta_id, orden, variante_id, producto_id, categoria_id, descripcion,
			cantidad, precio_lista, precio_cobrado, importe, total, alicuota_iva, costo_unitario)
		SELECT pg_temp_v7(ventas.creado_en), $1, ventas.id, o, v.ids[k], $2, $3, 'Remera de algodón · T' || k,
			1, total / 2, total / 2, total / 2, total / 2, 21, round(total / 3, 4)
		-- Sumar (numero + o) * 0 obliga a elegir una variante por línea, y no una sola para todas.
		FROM v, ventas, generate_series(1, 2) o, LATERAL (SELECT 1 + floor(random() * 1000 + (ventas.numero + o) * 0)::int AS k) azar
		WHERE ventas.negocio_id = $1`, n.ID, producto.ID, producto.CategoriaID)
	base.Ejecutar(t, `ANALYZE`)
	base.Ejecutar(t, `INSERT INTO movimientos_stock (id, negocio_id, sucursal_id, variante_id, tipo, cantidad, costo_unitario, documento_id, creado_por, creado_en)
		SELECT pg_temp_v7(v.creado_en), $1, v.sucursal_id, l.variante_id, 'venta', -l.cantidad, l.costo_unitario, v.id, v.creado_por, v.creado_en
		FROM ventas v JOIN venta_lineas l ON l.negocio_id = v.negocio_id AND l.venta_id = v.id
		WHERE v.negocio_id = $1 ORDER BY v.numero, l.orden`, n.ID)
	base.Ejecutar(t, `ANALYZE`)
	return n
}
