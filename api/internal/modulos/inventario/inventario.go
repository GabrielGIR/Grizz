// Package inventario es el módulo de los negocios que compran y venden
// mercadería: catálogo, precios, compras y stock.
package inventario

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
)

// Manejador atiende las rutas de catálogo y stock.
type Manejador struct{ Acceso *acceso.Guardia }

// Lo que sigue es para el núcleo, que lo usa a través de interfaces.

// HayStock dice si queda mercadería en una sucursal.
func (m *Manejador) HayStock(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) (bool, error) {
	hay, err := sqlcgen.New(tx).HayStock(ctx, sqlcgen.HayStockParams{NegocioID: negocioID, SucursalID: sucursalID})
	if err != nil {
		return false, fmt.Errorf("buscar stock en la sucursal: %w", err)
	}
	return hay, nil
}

// VolverAUsar desarchiva lo que tiene stock en una sucursal que se vuelve a abrir.
// Mientras estuvo cerrada se pudo archivar; ahora ese stock se tiene que ver.
func (m *Manejador) VolverAUsar(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) error {
	variantes, err := sqlcgen.New(tx).VariantesConStock(ctx, sqlcgen.VariantesConStockParams{NegocioID: negocioID, SucursalID: sucursalID})
	if err != nil {
		return fmt.Errorf("buscar stock en la sucursal: %w", err)
	}
	return desarchivar(ctx, tx, negocioID, variantes)
}

// CopiarPrecios le pone a una sucursal nueva los precios de otra.
func (m *Manejador) CopiarPrecios(ctx context.Context, tx pgx.Tx, negocioID, desde, hacia uuid.UUID) error {
	err := sqlcgen.New(tx).CopiarPrecios(ctx, sqlcgen.CopiarPreciosParams{NegocioID: negocioID, Desde: desde, Hacia: hacia})
	if err != nil {
		return fmt.Errorf("copiar los precios: %w", err)
	}
	return nil
}

// NombresDeProductos busca cómo se llaman, incluso los archivados.
func (m *Manejador) NombresDeProductos(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	filas, err := sqlcgen.New(tx).NombresDeProductos(ctx, sqlcgen.NombresDeProductosParams{NegocioID: negocioID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("buscar los nombres de los productos: %w", err)
	}
	nombres := make(map[uuid.UUID]string, len(filas))
	for _, f := range filas {
		nombres[f.ID] = f.Nombre
	}
	return nombres, nil
}

// NombresDeCategorias busca cómo se llaman, incluso las archivadas.
func (m *Manejador) NombresDeCategorias(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	filas, err := sqlcgen.New(tx).NombresDeCategorias(ctx, sqlcgen.NombresDeCategoriasParams{NegocioID: negocioID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("buscar los nombres de las categorías: %w", err)
	}
	nombres := make(map[uuid.UUID]string, len(filas))
	for _, f := range filas {
		nombres[f.ID] = f.Nombre
	}
	return nombres, nil
}
