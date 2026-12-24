package inventario

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errAjusteEnCero = problema.Nuevo(http.StatusUnprocessableEntity, "cantidad_en_cero",
		"el ajuste tiene que sumar o restar algo: la cantidad no puede ser cero")
	errAjusteCostoDelDueno = problema.Nuevo(http.StatusForbidden, "costo_solo_dueno",
		"solo el dueño puede indicar un costo en un ajuste: si entró mercadería, registrá una compra")
	errAjusteSinCosto = problema.Nuevo(http.StatusForbidden, "ajuste_sin_costo",
		"este producto todavía no tiene un costo en esta sucursal: registrá una compra")
	errAjusteFaltaElCosto = problema.Nuevo(http.StatusUnprocessableEntity, "falta_costo",
		"este producto todavía no tiene un costo en esta sucursal: indicá cuánto te costó cada uno")
	errAjusteStockCambio  = problema.Nuevo(http.StatusConflict, "stock_cambio", "el stock cambió mientras contabas")
	errAjusteSobraElCosto = problema.Nuevo(http.StatusUnprocessableEntity, "costo_de_mas",
		"el costo va solo si entra mercadería de un producto que nunca tuvo uno: para sumar a un costo nuevo, registrá una compra")
)

// RegistrarAjuste atiende POST /v1/ajustes.
func (m *Manejador) RegistrarAjuste(ctx context.Context, r contrato.RegistrarAjusteRequestObject) (contrato.RegistrarAjusteResponseObject, error) {
	negocioID, pedido := r.Params.XNegocioId, *r.Body
	if pedido.Cantidad.IsZero() {
		return nil, errAjusteEnCero
	}
	doc, nuevo, err := acceso.CrearDocumento(ctx, m.Acceso, negocioID, pedido.Id, pedido, acceso.Documento[contrato.Ajuste]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDeAjuste(ctx, sqlcgen.HashDeAjusteParams{NegocioID: negocioID, ID: pedido.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			return m.crearAjuste(ctx, tx, a, pedido, hash)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.Ajuste, error) {
			return leerAjuste(ctx, tx, a, pedido.Id)
		},
	})
	if err != nil {
		return nil, err
	}
	if nuevo {
		return contrato.RegistrarAjuste201JSONResponse(doc), nil
	}
	return contrato.RegistrarAjuste200JSONResponse(doc), nil
}

func (m *Manejador) crearAjuste(ctx context.Context, tx pgx.Tx, a acceso.Actor, pedido contrato.AjusteNuevo, hash []byte) error {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return err
	}
	if pedido.CostoUnitario != nil && !a.EsDueno() {
		return errAjusteCostoDelDueno
	}
	if err := a.Operar(ctx, tx, pedido.SucursalId); err != nil {
		return err
	}
	err := m.revisarMercaderia(ctx, tx, a, pedido.SucursalId, map[uuid.UUID]decimal.Decimal{pedido.VarianteId: pedido.Cantidad})
	if err != nil {
		return err
	}

	// El ajuste entra o sale al costo promedio vigente (CU-09). Se lee con la fila
	// bloqueada para que una compra no lo cambie en el medio.
	q := sqlcgen.New(tx)
	filas, err := q.BloquearStock(ctx, sqlcgen.BloquearStockParams{
		NegocioID: a.NegocioID, Sucursales: []uuid.UUID{pedido.SucursalId}, Variantes: []uuid.UUID{pedido.VarianteId},
	})
	if err != nil {
		return fmt.Errorf("bloquear el stock: %w", err)
	}
	stock := filas[0]
	if pedido.StockVisto != nil && !pedido.StockVisto.Equal(stock.Cantidad) {
		return errAjusteStockCambio.ConVariante(pedido.VarianteId).ConDetalle(fmt.Sprintf(
			"mientras contabas, el stock pasó de %s a %s: fijate si lo que contaste ya lo tiene en cuenta", enTexto(*pedido.StockVisto), enTexto(stock.Cantidad)))
	}
	costo := stock.CostoPromedio
	if pedido.CostoUnitario != nil {
		costo = *pedido.CostoUnitario
	}

	detalle := ""
	if pedido.Detalle != nil {
		detalle = *pedido.Detalle
	}
	creados, err := q.CrearAjuste(ctx, sqlcgen.CrearAjusteParams{
		ID: pedido.Id, NegocioID: a.NegocioID, SucursalID: pedido.SucursalId, VarianteID: pedido.VarianteId,
		Cantidad: pedido.Cantidad, CostoUnitario: costo, Motivo: string(pedido.Motivo), Detalle: detalle,
		HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("crear el ajuste: %w", err)
	}
	if creados == 0 {
		return acceso.ErrRepetido
	}

	// Recién acá, y no antes del INSERT: si llegan dos pedidos iguales a la vez,
	// el segundo ya ve el costo que dejó el primero. Tiene que recibir ese ajuste,
	// no un error.
	if err := revisarCostoDelAjuste(a, pedido, stock); err != nil {
		return err
	}
	_, err = aplicar(ctx, tx, a, movimiento{
		Tipo: ajuste, DocumentoID: pedido.Id, SucursalID: pedido.SucursalId, VarianteID: pedido.VarianteId,
		Cantidad: pedido.Cantidad, Costo: costo,
	})
	return err
}

// revisarCostoDelAjuste hace que nadie cambie el costo promedio con un número
// inventado (CU-09): se indica solo si no hay ninguno, y solo lo indica el dueño.
func revisarCostoDelAjuste(a acceso.Actor, pedido contrato.AjusteNuevo, stock sqlcgen.BloquearStockRow) error {
	nuncaTuvo := stock.Cantidad.IsZero() && stock.CostoPromedio.IsZero()
	haceFalta := pedido.Cantidad.IsPositive() && nuncaTuvo
	switch {
	case haceFalta && !a.EsDueno():
		return errAjusteSinCosto
	case haceFalta && pedido.CostoUnitario == nil:
		return errAjusteFaltaElCosto
	case !haceFalta && pedido.CostoUnitario != nil:
		return errAjusteSobraElCosto
	}
	return nil
}

func leerAjuste(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Ajuste, error) {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return contrato.Ajuste{}, err
	}
	f, err := sqlcgen.New(tx).VerAjuste(ctx, sqlcgen.VerAjusteParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Ajuste{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Ajuste{}, fmt.Errorf("leer el ajuste: %w", err)
	}
	if err := a.ExigirSucursal(f.SucursalID); err != nil {
		return contrato.Ajuste{}, err
	}
	return mostrarAjuste(f), nil
}

// enTexto escribe una cantidad para una persona: 1,5 y no 1.500.
func enTexto(cantidad decimal.Decimal) string { return strings.Replace(cantidad.String(), ".", ",", 1) }

// mostrarAjuste no incluye el costo: el contrato no lo tiene, para nadie.
func mostrarAjuste(f sqlcgen.VerAjusteRow) contrato.Ajuste {
	return contrato.Ajuste{
		Id:          f.ID,
		Sucursal:    contrato.Referencia{Id: f.SucursalID, Nombre: f.Sucursal},
		VarianteId:  f.VarianteID,
		Descripcion: describir(f.Producto, f.Valores),
		Cantidad:    f.Cantidad,
		Motivo:      contrato.MotivoAjuste(f.Motivo),
		Detalle:     f.Detalle,
		Usuario:     f.Usuario,
		CreadoEn:    f.CreadoEn,
	}
}
