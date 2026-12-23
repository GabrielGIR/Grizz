// Package negocios atiende la cuenta: el negocio, sus sucursales, su equipo y su
// plan.
package negocios

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
)

// Inventario es lo que las sucursales le piden al módulo que maneja la
// mercadería. El núcleo no lo importa: main se lo pasa ya armado (ADR-0001).
type Inventario interface {
	// HayStock dice si queda mercadería en una sucursal.
	HayStock(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) (bool, error)
	// CopiarPrecios le pone a una sucursal nueva los precios de otra.
	CopiarPrecios(ctx context.Context, tx pgx.Tx, negocioID, desde, hacia uuid.UUID) error
}

// Manejador atiende las rutas de la cuenta y del plan.
type Manejador struct {
	Acceso     *acceso.Guardia
	Inventario Inventario
}
