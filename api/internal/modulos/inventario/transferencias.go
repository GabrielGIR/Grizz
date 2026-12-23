package inventario

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errTransferenciaMismaSucursal = problema.Nuevo(http.StatusUnprocessableEntity, "misma_sucursal",
		"elegí dos sucursales distintas: la mercadería ya está ahí")
	errTransferenciaDestinoArchivado = problema.Nuevo(http.StatusConflict, "sucursal_archivada",
		"la sucursal de destino está archivada: elegí otra")
)

// RegistrarTransferencia atiende POST /v1/transferencias.
func (m *Manejador) RegistrarTransferencia(ctx context.Context, r contrato.RegistrarTransferenciaRequestObject) (contrato.RegistrarTransferenciaResponseObject, error) {
	negocioID, pedido := r.Params.XNegocioId, *r.Body
	if pedido.OrigenId == pedido.DestinoId {
		return nil, errTransferenciaMismaSucursal
	}
	cantidades := make(map[uuid.UUID]decimal.Decimal, len(pedido.Lineas))
	for _, l := range pedido.Lineas {
		if err := agregarMercaderia(cantidades, l.VarianteId, l.Cantidad); err != nil {
			return nil, err
		}
	}

	doc, nueva, err := acceso.CrearDocumento(ctx, m.Acceso, negocioID, pedido.Id, pedido, acceso.Documento[contrato.Transferencia]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDeTransferencia(ctx, sqlcgen.HashDeTransferenciaParams{NegocioID: negocioID, ID: pedido.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			return m.crearTransferencia(ctx, tx, a, pedido, cantidades, hash)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.Transferencia, error) {
			return leerTransferencia(ctx, tx, a, pedido.Id)
		},
	})
	if err != nil {
		return nil, err
	}
	if nueva {
		return contrato.RegistrarTransferencia201JSONResponse(doc), nil
	}
	return contrato.RegistrarTransferencia200JSONResponse(doc), nil
}

func (m *Manejador) crearTransferencia(ctx context.Context, tx pgx.Tx, a acceso.Actor, pedido contrato.TransferenciaNueva, cantidades map[uuid.UUID]decimal.Decimal, hash []byte) error {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return err
	}
	q := sqlcgen.New(tx)
	// Las dos sucursales, en orden: quien archiva varias a la vez al cambiar de
	// plan las bloquea en ese mismo orden, y así ninguno espera al otro.
	err := q.BloquearSucursales(ctx, sqlcgen.BloquearSucursalesParams{NegocioID: a.NegocioID, Sucursales: []uuid.UUID{pedido.OrigenId, pedido.DestinoId}})
	if err != nil {
		return fmt.Errorf("bloquear las sucursales: %w", err)
	}
	if err := a.Operar(ctx, tx, pedido.OrigenId); err != nil {
		return err
	}
	// El destino no pasa por Operar: un encargado manda mercadería desde la suya
	// hacia cualquier otra (CU-10).
	archivada, err := q.DestinoDeTransferencia(ctx, sqlcgen.DestinoDeTransferenciaParams{NegocioID: a.NegocioID, ID: pedido.DestinoId})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return acceso.ErrNoExiste
	case err != nil:
		return fmt.Errorf("buscar la sucursal de destino: %w", err)
	case archivada:
		return errTransferenciaDestinoArchivado
	}
	if err := m.revisarMercaderia(ctx, tx, a, pedido.OrigenId, cantidades); err != nil {
		return err
	}

	creadas, err := q.CrearTransferencia(ctx, sqlcgen.CrearTransferenciaParams{
		ID: pedido.Id, NegocioID: a.NegocioID, OrigenID: pedido.OrigenId, DestinoID: pedido.DestinoId,
		HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("crear la transferencia: %w", err)
	}
	if creadas == 0 {
		return acceso.ErrRepetido
	}
	costos, err := mudar(ctx, tx, a, pedido, cantidades)
	if err != nil {
		return err
	}
	for _, l := range pedido.Lineas {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generar el ID: %w", err)
		}
		err = q.CrearLineaDeTransferencia(ctx, sqlcgen.CrearLineaDeTransferenciaParams{
			ID: id, NegocioID: a.NegocioID, TransferenciaID: pedido.Id,
			VarianteID: l.VarianteId, Cantidad: l.Cantidad, CostoUnitario: costos[l.VarianteId],
		})
		if err != nil {
			return fmt.Errorf("crear la línea de la transferencia: %w", err)
		}
	}
	return nil
}

// mudar saca la mercadería de una sucursal y la entra en la otra, al costo con el
// que salió. Devuelve ese costo.
//
// Bloquea todo antes de mover nada. Sacar y entrar de a una bloquearía primero el
// origen y después el destino, y dos transferencias cruzadas, de A a B y de B a
// A, quedarían esperándose para siempre.
func mudar(ctx context.Context, tx pgx.Tx, a acceso.Actor, pedido contrato.TransferenciaNueva, cantidades map[uuid.UUID]decimal.Decimal) (map[uuid.UUID]decimal.Decimal, error) {
	variantes := slices.SortedFunc(maps.Keys(cantidades), enOrden)
	_, err := sqlcgen.New(tx).BloquearStock(ctx, sqlcgen.BloquearStockParams{
		NegocioID: a.NegocioID, Sucursales: []uuid.UUID{pedido.OrigenId, pedido.DestinoId}, Variantes: variantes,
	})
	if err != nil {
		return nil, fmt.Errorf("bloquear el stock: %w", err)
	}
	costos := make(map[uuid.UUID]decimal.Decimal, len(variantes))
	for _, id := range variantes {
		costo, err := aplicar(ctx, tx, a, movimiento{
			Tipo: transferenciaSalida, DocumentoID: pedido.Id, SucursalID: pedido.OrigenId, VarianteID: id, Cantidad: cantidades[id].Neg(),
		})
		if err != nil {
			return nil, err
		}
		_, err = aplicar(ctx, tx, a, movimiento{
			Tipo: transferenciaEntrada, DocumentoID: pedido.Id, SucursalID: pedido.DestinoId, VarianteID: id,
			Cantidad: cantidades[id], Costo: costo,
		})
		if err != nil {
			return nil, err
		}
		costos[id] = costo
	}
	return costos, nil
}

func leerTransferencia(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Transferencia, error) {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return contrato.Transferencia{}, err
	}
	q := sqlcgen.New(tx)
	t, err := q.VerTransferencia(ctx, sqlcgen.VerTransferenciaParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Transferencia{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Transferencia{}, fmt.Errorf("leer la transferencia: %w", err)
	}
	if err := a.ExigirSucursal(t.OrigenID); err != nil {
		return contrato.Transferencia{}, err
	}
	docs, err := mostrarTransferencias(ctx, q, a, []sqlcgen.ListarTransferenciasRow{sqlcgen.ListarTransferenciasRow(t)})
	if err != nil {
		return contrato.Transferencia{}, err
	}
	return docs[0], nil
}

// mostrarTransferencias les agrega sus líneas, que trae con una sola consulta. No
// incluye el costo: el contrato no lo tiene, para nadie.
func mostrarTransferencias(ctx context.Context, q *sqlcgen.Queries, a acceso.Actor, filas []sqlcgen.ListarTransferenciasRow) ([]contrato.Transferencia, error) {
	ids := make([]uuid.UUID, 0, len(filas))
	for _, f := range filas {
		ids = append(ids, f.ID)
	}
	todas, err := q.LineasDeTransferencias(ctx, sqlcgen.LineasDeTransferenciasParams{NegocioID: a.NegocioID, Transferencias: ids})
	if err != nil {
		return nil, fmt.Errorf("leer las líneas de las transferencias: %w", err)
	}
	lineas := make(map[uuid.UUID][]contrato.TransferenciaLinea, len(filas))
	for _, l := range todas {
		lineas[l.TransferenciaID] = append(lineas[l.TransferenciaID], contrato.TransferenciaLinea{
			VarianteId: l.VarianteID, Descripcion: describir(l.Nombre, l.Valores), Cantidad: l.Cantidad,
		})
	}

	docs := make([]contrato.Transferencia, 0, len(filas))
	for _, f := range filas {
		docs = append(docs, contrato.Transferencia{
			Id:       f.ID,
			Origen:   contrato.Referencia{Id: f.OrigenID, Nombre: f.Origen},
			Destino:  contrato.Referencia{Id: f.DestinoID, Nombre: f.Destino},
			Usuario:  f.Usuario,
			CreadoEn: f.CreadoEn,
			Lineas:   lineas[f.ID],
		})
	}
	return docs, nil
}
