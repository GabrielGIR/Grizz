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
	// Los de cualquier documento que mueve mercadería.
	errMercaderiaEnCero = problema.Nuevo(http.StatusUnprocessableEntity, "cantidad_en_cero",
		"la cantidad tiene que ser mayor que cero")
	errMercaderiaRepetida = problema.Nuevo(http.StatusUnprocessableEntity, "variante_repetida",
		"hay un producto dos veces en el pedido: juntalo en una sola línea")
	errMercaderiaEntera = problema.Nuevo(http.StatusUnprocessableEntity, "cantidad_con_decimales",
		"ese producto se maneja por unidad: poné una cantidad sin decimales")
	errMercaderiaArchivada = problema.Nuevo(http.StatusConflict, "variante_archivada",
		"ese producto está archivado: desarchivalo para que pueda entrar mercadería")

	errCompraProveedorArchivado = problema.Nuevo(http.StatusConflict, "proveedor_archivado",
		"ese proveedor está archivado: desarchivalo o elegí otro")
	errCompraMuyGrande = problema.Nuevo(http.StatusUnprocessableEntity, "total_muy_grande",
		"el total de la compra es demasiado grande: revisá las cantidades y los costos")
	errCompraConSalidas = problema.Nuevo(http.StatusConflict, "compra_con_salidas",
		"después de esta compra ya salió mercadería: registrá un ajuste en vez de anularla")
)

// maximoTotalCompra es lo más grande que entra en compras.total.
var maximoTotalCompra = decimal.RequireFromString("999999999999.99")

// RegistrarCompra atiende POST /v1/compras.
func (m *Manejador) RegistrarCompra(ctx context.Context, r contrato.RegistrarCompraRequestObject) (contrato.RegistrarCompraResponseObject, error) {
	negocioID, pedido := r.Params.XNegocioId, *r.Body
	cantidades := make(map[uuid.UUID]decimal.Decimal, len(pedido.Lineas))
	total := decimal.Zero
	for _, l := range pedido.Lineas {
		if err := agregarMercaderia(cantidades, l.VarianteId, l.Cantidad); err != nil {
			return nil, err
		}
		total = total.Add(l.Cantidad.Mul(l.CostoUnitario).Round(2))
	}
	if total.GreaterThan(maximoTotalCompra) {
		return nil, errCompraMuyGrande
	}

	doc, nueva, err := acceso.CrearDocumento(ctx, m.Acceso, negocioID, pedido.Id, pedido, acceso.Documento[contrato.Compra]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDeCompra(ctx, sqlcgen.HashDeCompraParams{NegocioID: negocioID, ID: pedido.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			return m.crearCompra(ctx, tx, a, pedido, cantidades, total, hash)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.Compra, error) {
			return leerCompra(ctx, tx, a, pedido.Id)
		},
	})
	if err != nil {
		return nil, err
	}
	if nueva {
		return contrato.RegistrarCompra201JSONResponse(doc), nil
	}
	return contrato.RegistrarCompra200JSONResponse(doc), nil
}

func (m *Manejador) crearCompra(ctx context.Context, tx pgx.Tx, a acceso.Actor, pedido contrato.CompraNueva, cantidades map[uuid.UUID]decimal.Decimal, total decimal.Decimal, hash []byte) error {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return err
	}
	if err := a.Operar(ctx, tx, pedido.SucursalId); err != nil {
		return err
	}
	if err := m.revisarMercaderia(ctx, tx, a, pedido.SucursalId, cantidades); err != nil {
		return err
	}
	q := sqlcgen.New(tx)
	if pedido.ProveedorId != nil {
		archivado, err := q.ProveedorDeCompra(ctx, sqlcgen.ProveedorDeCompraParams{NegocioID: a.NegocioID, ID: *pedido.ProveedorId})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return acceso.ErrNoExiste
		case err != nil:
			return fmt.Errorf("buscar al proveedor: %w", err)
		case archivado:
			return errCompraProveedorArchivado
		}
	}

	numero, err := a.SiguienteNumero(ctx, tx, pedido.SucursalId, compra)
	if err != nil {
		return err
	}
	creadas, err := q.CrearCompra(ctx, sqlcgen.CrearCompraParams{
		ID: pedido.Id, NegocioID: a.NegocioID, SucursalID: pedido.SucursalId, Numero: numero,
		ProveedorID: pedido.ProveedorId, Total: total, HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("crear la compra: %w", err)
	}
	if creadas == 0 {
		return acceso.ErrRepetido
	}

	for _, l := range pedido.Lineas {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generar el ID: %w", err)
		}
		err = q.CrearLineaDeCompra(ctx, sqlcgen.CrearLineaDeCompraParams{
			ID: id, NegocioID: a.NegocioID, CompraID: pedido.Id,
			VarianteID: l.VarianteId, Cantidad: l.Cantidad, CostoUnitario: l.CostoUnitario,
		})
		if err != nil {
			return fmt.Errorf("crear la línea de la compra: %w", err)
		}
	}
	lineas := slices.SortedFunc(slices.Values(pedido.Lineas), func(x, y contrato.CompraLineaNueva) int { return enOrden(x.VarianteId, y.VarianteId) })
	for _, l := range lineas {
		_, err := aplicar(ctx, tx, a, movimiento{
			Tipo: compra, DocumentoID: pedido.Id, SucursalID: pedido.SucursalId, VarianteID: l.VarianteId,
			Cantidad: l.Cantidad, Costo: l.CostoUnitario,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// VerCompra atiende GET /v1/compras/{id}.
func (m *Manejador) VerCompra(ctx context.Context, r contrato.VerCompraRequestObject) (contrato.VerCompraResponseObject, error) {
	var doc contrato.Compra
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) (err error) {
		doc, err = leerCompra(ctx, tx, a, r.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.VerCompra200JSONResponse(doc), nil
}

// AnularCompra atiende POST /v1/compras/{id}/anular.
func (m *Manejador) AnularCompra(ctx context.Context, r contrato.AnularCompraRequestObject) (contrato.AnularCompraResponseObject, error) {
	var doc contrato.Compra
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		c, err := q.BloquearCompra(ctx, sqlcgen.BloquearCompraParams{NegocioID: a.NegocioID, ID: r.Id})
		if errors.Is(err, pgx.ErrNoRows) {
			return acceso.ErrNoExiste
		}
		if err != nil {
			return fmt.Errorf("bloquear la compra: %w", err)
		}
		if err := a.ExigirSucursal(c.SucursalID); err != nil {
			return err
		}
		if !c.Anulada {
			if err := a.Operar(ctx, tx, c.SucursalID); err != nil {
				return err
			}
			if err := sacarCompraDelStock(ctx, tx, a, c.SucursalID, r.Id); err != nil {
				return err
			}
			err := q.AnularCompra(ctx, sqlcgen.AnularCompraParams{
				NegocioID: a.NegocioID, ID: r.Id, AnuladoPor: &a.UsuarioID, Motivo: &r.Body.Motivo,
			})
			if err != nil {
				return fmt.Errorf("anular la compra: %w", err)
			}
		}
		doc, err = leerCompra(ctx, tx, a, r.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.AnularCompra200JSONResponse(doc), nil
}

// sacarCompraDelStock deja el stock y el costo promedio como si la compra no
// hubiera existido. Solo se puede si después nada usó el promedio que dejó: ni una
// salida ni un ajuste. Si no, la cuenta daría cualquier cosa (ADR-0013).
//
// Es lo único que cambia el stock sin pasar por aplicar: ahí lo que sale, sale al
// promedio, y acá sale a lo que se pagó.
func sacarCompraDelStock(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID, compraID uuid.UUID) error {
	q := sqlcgen.New(tx)
	lineas, err := q.LineasDeCompra(ctx, sqlcgen.LineasDeCompraParams{NegocioID: a.NegocioID, CompraID: compraID})
	if err != nil {
		return fmt.Errorf("leer las líneas de la compra: %w", err)
	}
	slices.SortFunc(lineas, func(x, y sqlcgen.LineasDeCompraRow) int { return enOrden(x.VarianteID, y.VarianteID) })
	for _, l := range lineas {
		// Primero se bloquea y después se mira: si no, se podría vender justo en
		// el medio.
		_, err := q.BloquearStock(ctx, sqlcgen.BloquearStockParams{
			NegocioID: a.NegocioID, Sucursales: []uuid.UUID{sucursalID}, Variantes: []uuid.UUID{l.VarianteID},
		})
		if err != nil {
			return fmt.Errorf("bloquear el stock: %w", err)
		}
		usado, err := q.UsadoDespuesDeLaCompra(ctx, sqlcgen.UsadoDespuesDeLaCompraParams{
			NegocioID: a.NegocioID, SucursalID: sucursalID, VarianteID: l.VarianteID, CompraID: compraID,
		})
		if err != nil {
			return fmt.Errorf("buscar qué pasó después de la compra: %w", err)
		}
		if usado {
			return errCompraConSalidas.ConVariante(l.VarianteID).ConDetalle(fmt.Sprintf(
				"después de esta compra se vendió, se movió o se ajustó %s: registrá un ajuste en vez de anularla", describir(l.Nombre, l.Valores)))
		}
		err = q.SacarCompraDelStock(ctx, sqlcgen.SacarCompraDelStockParams{
			NegocioID: a.NegocioID, SucursalID: sucursalID, VarianteID: l.VarianteID, Sale: l.Cantidad, Costo: l.CostoUnitario,
		})
		if err != nil {
			return fmt.Errorf("sacar la compra del stock: %w", err)
		}
		err = anotar(ctx, tx, a, movimiento{
			Tipo: anulacionCompra, DocumentoID: compraID, SucursalID: sucursalID, VarianteID: l.VarianteID, Cantidad: l.Cantidad.Neg(),
		}, l.CostoUnitario)
		if err != nil {
			return err
		}
	}
	return nil
}

func leerCompra(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Compra, error) {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return contrato.Compra{}, err
	}
	q := sqlcgen.New(tx)
	c, err := q.VerCompra(ctx, sqlcgen.VerCompraParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Compra{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Compra{}, fmt.Errorf("leer la compra: %w", err)
	}
	if err := a.ExigirSucursal(c.SucursalID); err != nil {
		return contrato.Compra{}, err
	}
	lineas, err := q.LineasDeCompra(ctx, sqlcgen.LineasDeCompraParams{NegocioID: a.NegocioID, CompraID: id})
	if err != nil {
		return contrato.Compra{}, fmt.Errorf("leer las líneas de la compra: %w", err)
	}

	doc := contrato.Compra{
		Id:              c.ID,
		Numero:          acceso.Comprobante(c.SucursalNumero, c.Numero),
		Sucursal:        contrato.Referencia{Id: c.SucursalID, Nombre: c.Sucursal},
		Proveedor:       referenciaAlProveedor(c.ProveedorID, c.Proveedor),
		Usuario:         c.Usuario,
		CreadoEn:        c.CreadoEn,
		AnuladoEn:       c.AnuladoEn,
		MotivoAnulacion: c.MotivoAnulacion,
		Lineas:          make([]contrato.CompraLinea, 0, len(lineas)),
	}
	verCosto := veElCostoDeLaCompra(a, c.CreadoPor)
	if verCosto {
		doc.Total = &c.Total
	}
	for _, l := range lineas {
		linea := contrato.CompraLinea{VarianteId: l.VarianteID, Descripcion: describir(l.Nombre, l.Valores), Cantidad: l.Cantidad}
		if verCosto {
			linea.CostoUnitario = &l.CostoUnitario
		}
		doc.Lineas = append(doc.Lineas, linea)
	}
	return doc, nil
}

// veElCostoDeLaCompra dice si se le muestra cuánto costó. Un encargado ve solo lo
// que escribió él (sección 2 de los requisitos).
func veElCostoDeLaCompra(a acceso.Actor, creadaPor uuid.UUID) bool {
	return a.EsDueno() || a.UsuarioID == creadaPor
}

// referenciaAlProveedor devuelve nil si la compra no lo tiene.
func referenciaAlProveedor(id *uuid.UUID, nombre *string) *contrato.Referencia {
	if id == nil {
		return nil
	}
	return &contrato.Referencia{Id: *id, Nombre: *nombre}
}

// agregarMercaderia suma una línea de un pedido a lo que se va a mover de cada
// variante.
func agregarMercaderia(cantidades map[uuid.UUID]decimal.Decimal, varianteID uuid.UUID, cantidad decimal.Decimal) error {
	if !cantidad.IsPositive() {
		return errMercaderiaEnCero.ConVariante(varianteID)
	}
	if _, repetida := cantidades[varianteID]; repetida {
		return errMercaderiaRepetida.ConVariante(varianteID)
	}
	cantidades[varianteID] = cantidad
	return nil
}

// revisarMercaderia controla que esas variantes existan y se puedan mover en esa
// cantidad, positiva si entra y negativa si sale.
//
// Lo archivado no puede entrar, pero sí salir: si no, una sucursal con stock de
// algo archivado no se podría vaciar para cerrarla (RN-08).
func (m *Manejador) revisarMercaderia(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID uuid.UUID, cantidades map[uuid.UUID]decimal.Decimal) error {
	variantes := slices.SortedFunc(maps.Keys(cantidades), enOrden)
	// Primero se bloquea y después se mira: archivar no ve una entrada que todavía
	// no terminó, y quedaría archivado un producto con stock.
	err := sqlcgen.New(tx).BloquearProductosDeVariantes(ctx, sqlcgen.BloquearProductosDeVariantesParams{NegocioID: a.NegocioID, Variantes: variantes})
	if err != nil {
		return fmt.Errorf("bloquear los productos: %w", err)
	}
	articulos, err := m.Articulos(ctx, tx, a.NegocioID, sucursalID, variantes)
	if err != nil {
		return err
	}
	for _, id := range variantes {
		articulo, existe := articulos[id]
		switch {
		case !existe:
			return acceso.ErrNoExiste.ConVariante(id)
		case articulo.Archivado && cantidades[id].IsPositive():
			return errMercaderiaArchivada.ConVariante(id)
		case articulo.PorUnidad && !cantidades[id].IsInteger():
			return errMercaderiaEntera.ConVariante(id)
		}
	}
	return nil
}
