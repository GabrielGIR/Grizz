package analisis_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// catalogo hace de módulo de inventario, que el núcleo no puede importar.
type catalogo struct{}

func (catalogo) NombresDeProductos(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return nombres(ctx, tx, `SELECT id, nombre FROM productos WHERE negocio_id = $1 AND id = ANY($2)`, negocioID, ids)
}

func (catalogo) NombresDeCategorias(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return nombres(ctx, tx, `SELECT id, nombre FROM categorias WHERE negocio_id = $1 AND id = ANY($2)`, negocioID, ids)
}

func nombres(ctx context.Context, tx pgx.Tx, sql string, args ...any) (map[uuid.UUID]string, error) {
	filas, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	n := map[uuid.UUID]string{}
	var (
		id     uuid.UUID
		nombre string
	)
	_, err = pgx.ForEachRow(filas, []any{&id, &nombre}, func() error { n[id] = nombre; return nil })
	return n, err
}

func montar(t *testing.T) (*dbtest.Base, *analisis.Manejador) {
	t.Helper()
	base := dbtest.Nueva(t)
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	return base, &analisis.Manejador{Acceso: &acceso.Guardia{BD: bd}, Catalogo: catalogo{}}
}

// negocio es uno de prueba, con todo lo que hace falta para venderle algo.
type negocio struct {
	dbtest.Negocio
	base     *dbtest.Base
	ctx      context.Context // el del dueño
	sucursal uuid.UUID
}

// abrir crea un negocio que existe desde ese día y tiene plan Pro.
func abrir(t *testing.T, base *dbtest.Base, desde string) negocio {
	t.Helper()
	n := negocio{Negocio: base.CrearNegocio(t), base: base}
	n.ctx = auth.ConIdentidad(t.Context(), n.Dueno)
	n.sucursal = n.CrearSucursal(t, "Centro")
	base.Ejecutar(t, `UPDATE negocios SET creado_en = $2, prueba_hasta = $2, plan = 'pro', plan_vence_en = now() + interval '30 days'
		WHERE id = $1`, n.ID, hora(t, desde+" 10:00"))
	return n
}

// hora interpreta "2025-03-31 23:30" en la zona del negocio.
func hora(t *testing.T, texto string) time.Time {
	t.Helper()
	zona, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatal(err)
	}
	h, err := time.ParseInLocation("2006-01-02 15:04", texto, zona)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// linea es lo que se vende de un producto. Sin alícuota, 0; sin costo, 0.
type linea struct {
	producto dbtest.Producto
	cantidad string
	total    string
	alicuota string
	costo    string // por unidad
}

type pagos map[string]string // cuánto por cada medio

type venta struct {
	id     uuid.UUID
	lineas []uuid.UUID
}

// vender guarda una venta como la deja el paquete de ventas. Se escribe en la
// base para no depender de él.
func (n negocio) vender(t *testing.T, cuando string, p pagos, lineas ...linea) venta {
	t.Helper()
	return n.venderEn(t, n.sucursal, cuando, p, lineas...)
}

func (n negocio) venderEn(t *testing.T, sucursal uuid.UUID, cuando string, p pagos, lineas ...linea) venta {
	t.Helper()
	v := venta{id: dbtest.NuevoID(t)}
	total := decimal.Zero
	for _, l := range lineas {
		total = total.Add(decimal.RequireFromString(l.total))
	}
	n.base.Ejecutar(t, `INSERT INTO ventas (id, negocio_id, sucursal_id, numero, subtotal, descuento_medio_pago, total, hash_pedido, creado_por, creado_en)
		SELECT $1, $2, $3, coalesce(max(numero), 0) + 1, $4, 0, $4, '', $5, $6 FROM ventas WHERE negocio_id = $2 AND sucursal_id = $3`,
		v.id, n.ID, sucursal, total, n.DuenoID, hora(t, cuando))
	for i, l := range lineas {
		id := dbtest.NuevoID(t)
		v.lineas = append(v.lineas, id)
		n.base.Ejecutar(t, `INSERT INTO venta_lineas (id, negocio_id, venta_id, orden, variante_id, producto_id, categoria_id, descripcion,
				cantidad, precio_lista, precio_cobrado, importe, total, alicuota_iva, costo_unitario)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'algo', $8, $9, $9, $9, $9, $10, $11)`,
			id, n.ID, v.id, i, l.producto.Variantes[0], l.producto.ID, l.producto.CategoriaID,
			numero(l.cantidad), numero(l.total), numero(l.alicuota), numero(l.costo))
	}
	for medio, monto := range p {
		n.base.Ejecutar(t, `INSERT INTO venta_pagos (negocio_id, venta_id, medio, monto) VALUES ($1, $2, $3, $4)`, n.ID, v.id, medio, numero(monto))
	}
	return v
}

func (n negocio) anular(t *testing.T, v venta) {
	t.Helper()
	n.base.Ejecutar(t, `UPDATE ventas SET anulado_por = $2, anulado_en = creado_en, motivo_anulacion = 'error' WHERE id = $1`, v.id, n.DuenoID)
}

// devolver registra una devolución de una sola línea, en la sucursal de la venta.
func (n negocio) devolver(t *testing.T, cuando, medio string, v venta, linea int, cantidad, monto string) {
	t.Helper()
	id := dbtest.NuevoID(t)
	n.base.Ejecutar(t, `INSERT INTO devoluciones (id, negocio_id, sucursal_id, venta_id, numero, medio_reintegro, total, hash_pedido, creado_por, creado_en)
		SELECT $1, $2, v.sucursal_id, v.id, (SELECT count(*) + 1 FROM devoluciones WHERE negocio_id = $2), $4, $5, '', $6, $7
		FROM ventas v WHERE v.id = $3`, id, n.ID, v.id, medio, numero(monto), n.DuenoID, hora(t, cuando))
	n.base.Ejecutar(t, `INSERT INTO devolucion_lineas (id, negocio_id, devolucion_id, venta_linea_id, cantidad, monto)
		VALUES ($1, $2, $3, $4, $5, $6)`, dbtest.NuevoID(t), n.ID, id, v.lineas[linea], numero(cantidad), numero(monto))
}

// gastar registra un gasto por la API, en una categoría nueva.
func (n negocio) gastar(t *testing.T, m *analisis.Manejador, fecha, monto string) contrato.Gasto {
	t.Helper()
	pedido := contrato.GastoNuevo{Id: dbtest.NuevoID(t), Fecha: dia(t, fecha), Monto: numero(monto), CategoriaId: n.categoria(t, m)}
	r, err := m.RegistrarGasto(n.ctx, contrato.RegistrarGastoRequestObject{Params: contrato.RegistrarGastoParams{XNegocioId: n.ID}, Body: &pedido})
	if err != nil {
		t.Fatalf("registrar el gasto: %v", err)
	}
	return contrato.Gasto(r.(contrato.RegistrarGasto201JSONResponse))
}

func (n negocio) categoria(t *testing.T, m *analisis.Manejador) uuid.UUID {
	t.Helper()
	r, err := m.CrearGastoCategoria(n.ctx, contrato.CrearGastoCategoriaRequestObject{
		Params: contrato.CrearGastoCategoriaParams{XNegocioId: n.ID}, Body: &contrato.EtiquetaNueva{Nombre: "Alquiler " + uuid.NewString()},
	})
	if err != nil {
		t.Fatalf("crear la categoría: %v", err)
	}
	return r.(contrato.CrearGastoCategoria201JSONResponse).Id
}

func numero(texto string) decimal.Decimal {
	if texto == "" {
		return decimal.Zero
	}
	return decimal.RequireFromString(texto)
}

func dia(t *testing.T, texto string) types.Date {
	t.Helper()
	f, err := time.Parse(time.DateOnly, texto)
	if err != nil {
		t.Fatal(err)
	}
	return types.Date{Time: f}
}

func puntero[T any](v T) *T { return &v }

// codigo es el del problema, "" si no hubo error, o el texto de uno interno.
func codigo(err error) string {
	var p *problema.Problema
	switch {
	case err == nil:
		return ""
	case errors.As(err, &p):
		return p.Codigo
	}
	return err.Error()
}
