package inventario

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/pagina"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var errListadoCursor = problema.Nuevo(http.StatusBadRequest, "cursor_invalido", "ese cursor no es de esta lista")

// ListarStock atiende GET /v1/stock.
func (m *Manejador) ListarStock(ctx context.Context, r contrato.ListarStockRequestObject) (contrato.ListarStockResponseObject, error) {
	p := r.Params
	despues, err := leerCursorDeStock(p.Despues)
	if err != nil {
		return nil, err
	}
	limite := pagina.Limite(p.Limite)
	bajoMinimo := p.BajoMinimo != nil && *p.BajoMinimo

	var respuesta contrato.ListarStock200JSONResponse
	err = m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if bajoMinimo { // las alertas (CU-21)
			if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
				return err
			}
			if err := a.ExigirFuncion(planes.AlertasStock); err != nil {
				return err
			}
		}
		if err := exigirSucursalYVariante(ctx, tx, a, p.SucursalId, nil); err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).ListarStock(ctx, sqlcgen.ListarStockParams{
			NegocioID: a.NegocioID, SucursalID: p.SucursalId, CategoriaID: p.CategoriaId, BajoMinimo: bajoMinimo,
			Palabras: patronesDeStock(p.Buscar), Despues: despues, Limite: int32(limite + 1),
		})
		if err != nil {
			return fmt.Errorf("listar el stock: %w", err)
		}
		filas, respuesta.Siguiente = pagina.Cortar(filas, limite, func(f sqlcgen.ListarStockRow) pagina.Cursor {
			return pagina.Cursor{Clave: cursorDeStock, ID: f.VarianteID}
		})
		respuesta.Items = make([]contrato.StockItem, 0, len(filas))
		for _, f := range filas {
			item := contrato.StockItem{
				VarianteId:   f.VarianteID,
				ProductoId:   f.ProductoID,
				Descripcion:  describir(f.Nombre, f.Valores),
				Categoria:    f.Categoria,
				Unidad:       contrato.Unidad(f.Unidad),
				Sku:          f.Sku,
				CodigoBarras: f.CodigoBarras,
				Cantidad:     f.Cantidad,
				Minimo:       f.Minimo,
				Precio:       f.Precio,
			}
			if a.EsDueno() {
				item.CostoPromedio = &f.CostoPromedio
			}
			respuesta.Items = append(respuesta.Items, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// cursorDeStock es la clave de los cursores de ListarStock. No ordena nada: sirve
// para reconocer un cursor de otra lista.
const cursorDeStock = "stock"

func leerCursorDeStock(texto *string) (*uuid.UUID, error) {
	c, err := pagina.Leer(texto)
	if err != nil || c == nil {
		return nil, err
	}
	if c.Clave != cursorDeStock {
		return nil, errListadoCursor
	}
	return &c.ID, nil
}

// patronesDeStock separa lo que escribió la persona y arma un patrón de LIKE por
// palabra: así "casco negro" encuentra "Casco integral · M · Negro". Un % o un _
// que escribió la persona se busca tal cual.
func patronesDeStock(buscar *string) []string {
	if buscar == nil {
		return []string{}
	}
	palabras := strings.Fields(*buscar)
	for i, palabra := range palabras {
		palabras[i] = "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(palabra) + "%"
	}
	return palabras
}

// ListarMovimientos atiende GET /v1/stock/movimientos.
func (m *Manejador) ListarMovimientos(ctx context.Context, r contrato.ListarMovimientosRequestObject) (contrato.ListarMovimientosResponseObject, error) {
	p := r.Params
	antesDe, err := leerCursorDeMovimientos(p.Despues)
	if err != nil {
		return nil, err
	}
	limite := pagina.Limite(p.Limite)

	var respuesta contrato.ListarMovimientos200JSONResponse
	err = m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		if err := exigirSucursalYVariante(ctx, tx, a, p.SucursalId, &p.VarianteId); err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).ListarMovimientos(ctx, sqlcgen.ListarMovimientosParams{
			NegocioID: a.NegocioID, SucursalID: p.SucursalId, VarianteID: p.VarianteId, AntesDe: antesDe, Limite: int32(limite + 1),
		})
		if err != nil {
			return fmt.Errorf("listar los movimientos: %w", err)
		}
		filas, respuesta.Siguiente = pagina.Cortar(filas, limite, func(f sqlcgen.ListarMovimientosRow) pagina.Cursor {
			return pagina.Cursor{Clave: strconv.FormatInt(f.Orden, 10), ID: f.ID}
		})
		respuesta.Items = make([]contrato.Movimiento, 0, len(filas))
		for _, f := range filas {
			item := contrato.Movimiento{
				Id:          f.ID,
				Tipo:        contrato.TipoMovimiento(f.Tipo),
				Cantidad:    f.Cantidad,
				Saldo:       f.Saldo,
				DocumentoId: f.DocumentoID,
				Usuario:     f.Usuario,
				CreadoEn:    f.CreadoEn,
			}
			if a.EsDueno() {
				item.CostoUnitario = &f.CostoUnitario
			}
			respuesta.Items = append(respuesta.Items, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// leerCursorDeMovimientos devuelve el orden del último que se mostró.
func leerCursorDeMovimientos(texto *string) (*int64, error) {
	c, err := pagina.Leer(texto)
	if err != nil || c == nil {
		return nil, err
	}
	orden, err := strconv.ParseInt(c.Clave, 10, 64)
	if err != nil {
		return nil, errListadoCursor
	}
	return &orden, nil
}

// exigirSucursalYVariante controla que la persona trabaje en esa sucursal, y que la
// sucursal y la variante sean de este negocio. varianteID puede ser nil.
func exigirSucursalYVariante(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID uuid.UUID, varianteID *uuid.UUID) error {
	if err := a.ExigirSucursal(sucursalID); err != nil {
		return err
	}
	existe, err := sqlcgen.New(tx).ExisteSucursalYVariante(ctx, sqlcgen.ExisteSucursalYVarianteParams{
		NegocioID: a.NegocioID, SucursalID: sucursalID, VarianteID: varianteID,
	})
	if err != nil {
		return fmt.Errorf("buscar la sucursal y la variante: %w", err)
	}
	if !existe {
		return acceso.ErrNoExiste
	}
	return nil
}

// ListarCompras atiende GET /v1/compras.
func (m *Manejador) ListarCompras(ctx context.Context, r contrato.ListarComprasRequestObject) (contrato.ListarComprasResponseObject, error) {
	p := r.Params
	antesDe, antesID, err := pagina.LeerPorFecha(p.Despues)
	if err != nil {
		return nil, err
	}
	limite := pagina.Limite(p.Limite)

	var respuesta contrato.ListarCompras200JSONResponse
	err = m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		sucursalID, err := filtroDeDocumentos(a, p.SucursalId)
		if err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).ListarCompras(ctx, sqlcgen.ListarComprasParams{
			NegocioID: a.NegocioID, SucursalID: sucursalID, AntesDe: antesDe, AntesID: antesID, Limite: int32(limite + 1),
		})
		if err != nil {
			return fmt.Errorf("listar las compras: %w", err)
		}
		filas, respuesta.Siguiente = pagina.Cortar(filas, limite, func(f sqlcgen.ListarComprasRow) pagina.Cursor {
			return pagina.PorFecha(f.CreadoEn, f.ID)
		})
		respuesta.Items = make([]contrato.CompraResumen, 0, len(filas))
		for _, f := range filas {
			item := contrato.CompraResumen{
				Id:        f.ID,
				Numero:    acceso.Comprobante(f.SucursalNumero, f.Numero),
				Sucursal:  contrato.Referencia{Id: f.SucursalID, Nombre: f.Sucursal},
				Proveedor: referenciaAlProveedor(f.ProveedorID, f.Proveedor),
				Usuario:   f.Usuario,
				CreadoEn:  f.CreadoEn,
				AnuladoEn: f.AnuladoEn,
			}
			if veElCostoDeLaCompra(a, f.CreadoPor) {
				item.Total = &f.Total
			}
			respuesta.Items = append(respuesta.Items, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// ListarAjustes atiende GET /v1/ajustes.
func (m *Manejador) ListarAjustes(ctx context.Context, r contrato.ListarAjustesRequestObject) (contrato.ListarAjustesResponseObject, error) {
	p := r.Params
	antesDe, antesID, err := pagina.LeerPorFecha(p.Despues)
	if err != nil {
		return nil, err
	}
	limite := pagina.Limite(p.Limite)

	var respuesta contrato.ListarAjustes200JSONResponse
	err = m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		sucursalID, err := filtroDeDocumentos(a, p.SucursalId)
		if err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).ListarAjustes(ctx, sqlcgen.ListarAjustesParams{
			NegocioID: a.NegocioID, SucursalID: sucursalID, AntesDe: antesDe, AntesID: antesID, Limite: int32(limite + 1),
		})
		if err != nil {
			return fmt.Errorf("listar los ajustes: %w", err)
		}
		filas, respuesta.Siguiente = pagina.Cortar(filas, limite, func(f sqlcgen.ListarAjustesRow) pagina.Cursor {
			return pagina.PorFecha(f.CreadoEn, f.ID)
		})
		respuesta.Items = make([]contrato.Ajuste, 0, len(filas))
		for _, f := range filas {
			respuesta.Items = append(respuesta.Items, mostrarAjuste(sqlcgen.VerAjusteRow(f)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// ListarTransferencias atiende GET /v1/transferencias.
func (m *Manejador) ListarTransferencias(ctx context.Context, r contrato.ListarTransferenciasRequestObject) (contrato.ListarTransferenciasResponseObject, error) {
	p := r.Params
	antesDe, antesID, err := pagina.LeerPorFecha(p.Despues)
	if err != nil {
		return nil, err
	}
	limite := pagina.Limite(p.Limite)

	var respuesta contrato.ListarTransferencias200JSONResponse
	err = m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		sucursalID, err := filtroDeDocumentos(a, p.SucursalId)
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		filas, err := q.ListarTransferencias(ctx, sqlcgen.ListarTransferenciasParams{
			NegocioID: a.NegocioID, SucursalID: sucursalID, AntesDe: antesDe, AntesID: antesID, Limite: int32(limite + 1),
		})
		if err != nil {
			return fmt.Errorf("listar las transferencias: %w", err)
		}
		filas, respuesta.Siguiente = pagina.Cortar(filas, limite, func(f sqlcgen.ListarTransferenciasRow) pagina.Cursor {
			return pagina.PorFecha(f.CreadoEn, f.ID)
		})
		respuesta.Items, err = mostrarTransferencias(ctx, q, a, filas)
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// filtroDeDocumentos dice de qué sucursal mostrar las compras, los ajustes y las
// transferencias. Un empleado no los ve.
func filtroDeDocumentos(a acceso.Actor, pedida *uuid.UUID) (*uuid.UUID, error) {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return nil, err
	}
	return a.FiltroSucursal(pedida)
}
