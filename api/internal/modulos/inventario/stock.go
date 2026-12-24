package inventario

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/ventas"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// ErrSinStock lleva la variante que no alcanzó.
var ErrSinStock = problema.Nuevo(http.StatusConflict, "sin_stock", "no hay stock suficiente")

// Los tipos de movimiento que no están en ventas.
const (
	cargaInicial         = "carga_inicial"
	compra               = "compra"
	anulacionCompra      = "anulacion_compra"
	venta                = "venta"
	ajuste               = "ajuste"
	transferenciaSalida  = "transferencia_salida"
	transferenciaEntrada = "transferencia_entrada"
)

// movimiento es un cambio de stock.
type movimiento struct {
	Tipo        string
	DocumentoID uuid.UUID // la venta, compra o ajuste que lo causa
	SucursalID  uuid.UUID
	VarianteID  uuid.UUID
	Cantidad    decimal.Decimal // positiva si entra, negativa si sale
	Costo       decimal.Decimal // por unidad, solo si entra: lo que sale, sale al promedio
}

// aplicar cambia el stock y deja anotado por qué. Es la única función que toca
// esas tablas (ADR-0007), salvo la anulación de una compra. Devuelve el costo
// unitario del movimiento.
//
// Primero el saldo y después el movimiento: actualizar la fila de stock la
// bloquea, y así los movimientos de una variante quedan en su orden real.
//
// Quien mueve varias variantes tiene que hacerlo en el orden de enOrden.
func aplicar(ctx context.Context, tx pgx.Tx, a acceso.Actor, m movimiento) (costo decimal.Decimal, err error) {
	q := sqlcgen.New(tx)
	if m.Cantidad.IsPositive() {
		costo = m.Costo
		err = q.EntrarStock(ctx, sqlcgen.EntrarStockParams{
			NegocioID: a.NegocioID, SucursalID: m.SucursalID, VarianteID: m.VarianteID,
			Cantidad: m.Cantidad, CostoPromedio: m.Costo,
		})
	} else {
		costo, err = q.SacarStock(ctx, sqlcgen.SacarStockParams{
			NegocioID: a.NegocioID, SucursalID: m.SucursalID, VarianteID: m.VarianteID, Sale: m.Cantidad.Neg(),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return decimal.Zero, ErrSinStock.ConVariante(m.VarianteID)
		}
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("mover stock: %w", err)
	}
	return costo, anotar(ctx, tx, a, m, costo)
}

// anotar guarda el movimiento, ya con el stock cambiado.
func anotar(ctx context.Context, tx pgx.Tx, a acceso.Actor, m movimiento, costo decimal.Decimal) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generar el ID: %w", err)
	}
	err = sqlcgen.New(tx).AnotarMovimiento(ctx, sqlcgen.AnotarMovimientoParams{
		ID: id, NegocioID: a.NegocioID, SucursalID: m.SucursalID, VarianteID: m.VarianteID,
		Tipo: m.Tipo, Cantidad: m.Cantidad, CostoUnitario: costo, DocumentoID: m.DocumentoID, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("anotar el movimiento: %w", err)
	}
	return nil
}

// enOrden es el orden en el que se bloquean las filas de stock. Si todos usan el
// mismo, dos documentos con los mismos productos se esperan; si no, cada uno
// podría quedar esperando al otro para siempre (ADR-0013).
func enOrden(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }

// describir arma cómo se muestra una variante: "Casco integral · M · Negro".
func describir(producto string, valores []string) string {
	return strings.Join(append([]string{producto}, valores...), " · ")
}

// Articulos busca lo que hace falta para vender esas variantes en esa sucursal.
func (m *Manejador) Articulos(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID, variantes []uuid.UUID) (map[uuid.UUID]ventas.Articulo, error) {
	filas, err := sqlcgen.New(tx).ArticulosParaVender(ctx, sqlcgen.ArticulosParaVenderParams{
		NegocioID: negocioID, SucursalID: sucursalID, Variantes: variantes,
	})
	if err != nil {
		return nil, fmt.Errorf("buscar los artículos: %w", err)
	}
	articulos := make(map[uuid.UUID]ventas.Articulo, len(filas))
	for _, f := range filas {
		articulos[f.ID] = ventas.Articulo{
			ProductoID:  f.ProductoID,
			CategoriaID: f.CategoriaID,
			Descripcion: describir(f.Nombre, f.Valores),
			PorUnidad:   f.Unidad == "unidad",
			Archivado:   f.Archivado,
			AlicuotaIVA: f.AlicuotaIva,
			Precio:      f.Precio,
			Stock:       f.Stock,
		}
	}
	return articulos, nil
}

// Descontar saca la mercadería de una venta y devuelve a qué costo salió cada
// variante.
func (m *Manejador) Descontar(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID, ventaID uuid.UUID, cantidades map[uuid.UUID]decimal.Decimal) (map[uuid.UUID]decimal.Decimal, error) {
	costos := make(map[uuid.UUID]decimal.Decimal, len(cantidades))
	for _, id := range slices.SortedFunc(maps.Keys(cantidades), enOrden) {
		costo, err := aplicar(ctx, tx, a, movimiento{
			Tipo: venta, DocumentoID: ventaID, SucursalID: sucursalID, VarianteID: id, Cantidad: cantidades[id].Neg(),
		})
		if err != nil {
			return nil, err
		}
		costos[id] = costo
	}
	return costos, nil
}

// Reingresar devuelve mercadería al stock, al costo con el que salió. Si el
// producto se había archivado, vuelve a estar en uso: archivado, su stock no se
// vería en ningún lado.
func (m *Manejador) Reingresar(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID, documentoID uuid.UUID, tipo string, entradas []ventas.Entrada) error {
	entradas = slices.SortedFunc(slices.Values(entradas), func(x, y ventas.Entrada) int { return enOrden(x.VarianteID, y.VarianteID) })
	variantes := make([]uuid.UUID, len(entradas))
	for i, e := range entradas {
		variantes[i] = e.VarianteID
	}
	if err := desarchivar(ctx, tx, a.NegocioID, variantes); err != nil {
		return err
	}
	for _, e := range entradas {
		_, err := aplicar(ctx, tx, a, movimiento{
			Tipo: tipo, DocumentoID: documentoID, SucursalID: sucursalID, VarianteID: e.VarianteID,
			Cantidad: e.Cantidad, Costo: e.CostoUnitario,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// desarchivar vuelve a poner en uso lo que tiene stock otra vez. Primero bloquea los
// productos: así, si alguien los está archivando, espera y ve cómo quedaron.
func desarchivar(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, variantes []uuid.UUID) error {
	q := sqlcgen.New(tx)
	if err := q.BloquearProductosParaReingresar(ctx, sqlcgen.BloquearProductosParaReingresarParams{NegocioID: negocioID, Variantes: variantes}); err != nil {
		return fmt.Errorf("bloquear los productos: %w", err)
	}
	if err := q.Desarchivar(ctx, sqlcgen.DesarchivarParams{NegocioID: negocioID, Variantes: variantes}); err != nil {
		return fmt.Errorf("desarchivar los productos: %w", err)
	}
	return nil
}
