// Package analisis responde cuánto gana el negocio: gastos, dashboard y reportes.
package analisis

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
)

// Catalogo le pone nombre a lo vendido. Las ventas guardan los IDs de producto y
// categoría, pero sus tablas son del módulo de inventario (ADR-0001).
type Catalogo interface {
	NombresDeProductos(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
	NombresDeCategorias(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Manejador atiende las rutas de gastos, dashboard y reportes.
type Manejador struct {
	Acceso   *acceso.Guardia
	Catalogo Catalogo
}
