package administracion

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/exportacion"
)

// Exportar escribe el mismo .zip que baja el dueño, sin el tope de tamaño: es la
// salida para quien recibe exportacion_muy_grande (CU-23).
func (a *Admin) Exportar(ctx context.Context, id uuid.UUID, destino io.Writer) error {
	n, err := sqlcgen.New(a.BD).Negocio(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoExiste
	}
	if err != nil {
		return fmt.Errorf("buscar el negocio: %w", err)
	}
	zona, err := zonaDe(n.ZonaHoraria)
	if err != nil {
		return err
	}
	// Todas las tablas se leen como estaban en el mismo momento: si alguien vende
	// mientras tanto, no puede salir la venta sin su movimiento de stock.
	una := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, a.BD, una, func(tx pgx.Tx) error {
		return exportacion.Escribir(ctx, tx, destino, id, zona, a.Ahora)
	})
	if err != nil {
		return err
	}
	a.decir("%s: exportado. Mandáselo solo al dueño, que figura en: grizz-admin estado %s", n.Nombre, id)
	return nil
}
