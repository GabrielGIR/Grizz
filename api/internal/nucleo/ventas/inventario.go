package ventas

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
)

// Inventario es lo que una venta le pide al módulo que maneja la mercadería. El
// núcleo no lo importa: main se lo pasa ya armado (ADR-0001).
type Inventario interface {
	// Articulos busca lo que hace falta para vender esas variantes en esa
	// sucursal. Las que no existen no están en el resultado.
	Articulos(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID, variantes []uuid.UUID) (map[uuid.UUID]Articulo, error)
	// Descontar saca la mercadería de una venta y devuelve el costo unitario de
	// cada variante. Si alguna no alcanza, devuelve un problema con su ID.
	Descontar(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID, ventaID uuid.UUID, cantidades map[uuid.UUID]decimal.Decimal) (map[uuid.UUID]decimal.Decimal, error)
	// Reingresar devuelve mercadería al stock, al costo con el que salió. tipo es
	// AnulacionVenta o Devolucion.
	Reingresar(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID, documentoID uuid.UUID, tipo string, entradas []Entrada) error
}

// Los movimientos de stock que causa este paquete.
const (
	AnulacionVenta = "anulacion_venta"
	Devolucion     = "devolucion"
)

// Articulo es una variante, vista desde el mostrador de una sucursal.
type Articulo struct {
	ProductoID  uuid.UUID
	CategoriaID uuid.UUID
	Descripcion string // "Casco integral · M · Negro"
	// PorUnidad es si se vende de a uno: su cantidad no puede tener decimales.
	PorUnidad   bool
	Archivado   bool
	AlicuotaIVA decimal.Decimal
	Precio      *decimal.Decimal // nil: esa sucursal todavía no le puso precio
	Stock       decimal.Decimal
}

// Entrada es mercadería que vuelve al stock.
type Entrada struct {
	VarianteID    uuid.UUID
	Cantidad      decimal.Decimal
	CostoUnitario decimal.Decimal
}
