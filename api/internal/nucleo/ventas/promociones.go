package ventas

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/ventas/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errPromocionGlobal = problema.Nuevo(http.StatusForbidden, "rol_no_permitido",
		"las promociones de todas las sucursales son del dueño: elegí la tuya")
	errPromocionInvalida = problema.Nuevo(http.StatusUnprocessableEntity, "promocion_invalida", "")
	errAlargarPromocion  = problema.Nuevo(http.StatusUnprocessableEntity, "promocion_invalida",
		"una promoción solo se puede acortar: para que dure más, creá otra")
)

// ListarPromociones atiende GET /v1/promociones.
func (m *Manejador) ListarPromociones(ctx context.Context, r contrato.ListarPromocionesRequestObject) (contrato.ListarPromocionesResponseObject, error) {
	respuesta := contrato.ListarPromociones200JSONResponse{}
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		sucursal, err := a.FiltroSucursal(r.Params.SucursalId)
		if err != nil {
			return err
		}
		promociones, err := buscarPromociones(ctx, tx, a, sucursal, nil, r.Params.Vigentes != nil && *r.Params.Vigentes)
		for _, p := range promociones {
			respuesta = append(respuesta, mostrarPromocion(p, a.Hoy()))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// CrearPromocion atiende POST /v1/promociones.
func (m *Manejador) CrearPromocion(ctx context.Context, r contrato.CrearPromocionRequestObject) (contrato.CrearPromocionResponseObject, error) {
	var respuesta contrato.CrearPromocion201JSONResponse
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		if r.Body.SucursalId != nil {
			if err := a.Operar(ctx, tx, *r.Body.SucursalId); err != nil {
				return err
			}
		} else if !a.EsDueno() {
			return errPromocionGlobal
		}
		if motivo := revisarPromocion(*r.Body, a.Hoy()); motivo != "" {
			return errPromocionInvalida.ConDetalle(motivo)
		}
		id, err := guardarPromocion(ctx, tx, a, *r.Body)
		if err != nil {
			return err
		}
		p, err := verPromocion(ctx, tx, a, id)
		respuesta = contrato.CrearPromocion201JSONResponse(p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// revisarPromocion devuelve qué está mal, o "" si está bien. Cada tipo usa unos
// campos y no los otros; la base controla lo mismo, pero sin decir cuál falla.
func revisarPromocion(p contrato.PromocionNueva, hoy time.Time) string {
	alcance := len(lista(p.ProductoIds)) + len(lista(p.CategoriaIds))
	deCantidad := p.Lleva != nil || p.Paga != nil || p.CombinaVariantes != nil || p.Gratis != nil

	switch p.Tipo {
	case contrato.TipoPromocionPorcentaje, contrato.TipoPromocionMedioPago:
		if deCantidad {
			return "lleva, paga, combina_variantes y gratis son solo de las promociones de cantidad"
		}
		if p.Porcentaje == nil || !p.Porcentaje.IsPositive() || p.Porcentaje.GreaterThan(cien) {
			return "el porcentaje va de 0,01 a 100"
		}
	case contrato.TipoPromocionCantidad:
		if p.Porcentaje != nil {
			return "una promoción de cantidad no lleva porcentaje"
		}
		if p.Lleva == nil || p.Paga == nil || p.CombinaVariantes == nil || p.Gratis == nil {
			return "completá cuántas lleva, cuántas paga, si combina variantes y cuáles son gratis"
		}
		if *p.Lleva <= *p.Paga {
			return "tiene que llevar más unidades de las que paga"
		}
	}

	if p.Tipo == contrato.TipoPromocionMedioPago {
		if p.MedioPago == nil {
			return "elegí el medio de pago"
		}
		if alcance > 0 {
			return "el descuento por medio de pago se aplica a toda la venta: no lleva productos ni categorías"
		}
	} else {
		if p.MedioPago != nil {
			return "el medio de pago es solo para el descuento por medio de pago"
		}
		if alcance == 0 {
			return "elegí a qué productos o categorías se aplica"
		}
	}

	if p.Hasta.Before(p.Desde.Time) {
		return "la promoción termina antes de empezar"
	}
	if p.Hasta.Before(hoy) {
		return "la promoción ya habría terminado: corregí la fecha"
	}
	return ""
}

func guardarPromocion(ctx context.Context, tx pgx.Tx, a acceso.Actor, p contrato.PromocionNueva) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return id, fmt.Errorf("generar el ID: %w", err)
	}
	q := sqlcgen.New(tx)
	err = q.CrearPromocion(ctx, sqlcgen.CrearPromocionParams{
		ID: id, NegocioID: a.NegocioID, SucursalID: p.SucursalId, Nombre: strings.TrimSpace(p.Nombre), Tipo: string(p.Tipo),
		Porcentaje: p.Porcentaje, Lleva: entero32(p.Lleva), Paga: entero32(p.Paga), CombinaVariantes: p.CombinaVariantes,
		Gratis: (*string)(p.Gratis), MedioPago: (*string)(p.MedioPago),
		Desde: p.Desde.Time, Hasta: p.Hasta.Time, CreadoPor: a.UsuarioID,
	})
	if err == nil {
		err = q.AplicarPromocionAProductos(ctx, sqlcgen.AplicarPromocionAProductosParams{
			NegocioID: a.NegocioID, PromocionID: id, Productos: lista(p.ProductoIds),
		})
	}
	if err == nil {
		err = q.AplicarPromocionACategorias(ctx, sqlcgen.AplicarPromocionACategoriasParams{
			NegocioID: a.NegocioID, PromocionID: id, Categorias: lista(p.CategoriaIds),
		})
	}
	if db.NoExiste(err) {
		return id, acceso.ErrNoExiste.ConDetalle("alguno de los productos o categorías no existe")
	}
	if err != nil {
		return id, fmt.Errorf("guardar la promoción: %w", err)
	}
	return id, nil
}

// CambiarPromocion atiende PATCH /v1/promociones/{id}. No cambia las condiciones:
// así una venta vieja siempre explica su precio (RN-13).
func (m *Manejador) CambiarPromocion(ctx context.Context, r contrato.CambiarPromocionRequestObject) (contrato.CambiarPromocionResponseObject, error) {
	var respuesta contrato.CambiarPromocion200JSONResponse
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		p, err := q.PromocionParaCambiar(ctx, sqlcgen.PromocionParaCambiarParams{NegocioID: a.NegocioID, ID: r.Id})
		if errors.Is(err, pgx.ErrNoRows) {
			return acceso.ErrNoExiste
		}
		if err != nil {
			return fmt.Errorf("buscar la promoción: %w", err)
		}
		if p.SucursalID == nil && !a.EsDueno() {
			return errPromocionGlobal
		}
		if p.SucursalID != nil {
			if err := a.ExigirSucursal(*p.SucursalID); err != nil {
				return err
			}
		}

		if r.Body.Hasta != nil {
			if r.Body.Hasta.After(p.Hasta) {
				return errAlargarPromocion
			}
			if r.Body.Hasta.Before(p.Desde) {
				return errPromocionInvalida.ConDetalle("la promoción terminaría antes de empezar: desactivala")
			}
			p.Hasta = r.Body.Hasta.Time
		}
		if r.Body.Activa != nil {
			p.Activa = *r.Body.Activa
		}
		if r.Body.Archivada != nil && *r.Body.Archivada != (p.ArchivadoEn != nil) {
			p.ArchivadoEn = nil
			if *r.Body.Archivada {
				p.ArchivadoEn = &a.Ahora
			}
		}
		err = q.CambiarPromocion(ctx, sqlcgen.CambiarPromocionParams{
			NegocioID: a.NegocioID, ID: r.Id, Activa: p.Activa, Hasta: p.Hasta, ArchivadoEn: p.ArchivadoEn,
		})
		if err != nil {
			return fmt.Errorf("cambiar la promoción: %w", err)
		}
		cambiada, err := verPromocion(ctx, tx, a, r.Id)
		respuesta = contrato.CambiarPromocion200JSONResponse(cambiada)
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

type promocion = sqlcgen.ListarPromocionesRow

func buscarPromociones(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursal, id *uuid.UUID, soloVigentes bool) ([]promocion, error) {
	ps, err := sqlcgen.New(tx).ListarPromociones(ctx, sqlcgen.ListarPromocionesParams{
		NegocioID: a.NegocioID, SucursalID: sucursal, ID: id, SoloVigentes: soloVigentes, Hoy: a.Hoy(),
	})
	if err != nil {
		return nil, fmt.Errorf("listar las promociones: %w", err)
	}
	return ps, nil
}

func verPromocion(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Promocion, error) {
	ps, err := buscarPromociones(ctx, tx, a, nil, &id, false)
	if err != nil {
		return contrato.Promocion{}, err
	}
	if len(ps) != 1 {
		return contrato.Promocion{}, acceso.ErrNoExiste
	}
	return mostrarPromocion(ps[0], a.Hoy()), nil
}

func mostrarPromocion(p promocion, hoy time.Time) contrato.Promocion {
	return contrato.Promocion{
		Id: p.ID, Nombre: p.Nombre, Tipo: contrato.TipoPromocion(p.Tipo), SucursalId: p.SucursalID,
		Porcentaje: p.Porcentaje, Lleva: entero(p.Lleva), Paga: entero(p.Paga), CombinaVariantes: p.CombinaVariantes,
		Gratis: (*contrato.UnidadesGratis)(p.Gratis), MedioPago: (*contrato.MedioPago)(p.MedioPago),
		ProductoIds: p.ProductoIds, CategoriaIds: p.CategoriaIds,
		Desde: types.Date{Time: p.Desde}, Hasta: types.Date{Time: p.Hasta},
		Activa: p.Activa, Archivada: p.Archivada,
		Vigente: p.Activa && !p.Archivada && !hoy.Before(p.Desde) && !hoy.After(p.Hasta),
	}
}

// corresponde dice si una promoción se puede elegir para un artículo.
func corresponde(p promocion, art Articulo) bool {
	return p.Tipo != string(contrato.TipoPromocionMedioPago) &&
		(slices.Contains(p.ProductoIds, art.ProductoID) || slices.Contains(p.CategoriaIds, art.CategoriaID))
}

// descuento la pasa a lo que entiende Cobrar.
func descuento(p promocion) Descuento {
	if p.Tipo == string(contrato.TipoPromocionPorcentaje) {
		return Porcentaje{*p.Porcentaje}
	}
	return Cantidad{
		PromocionID: p.ID, Lleva: int64(*p.Lleva), Paga: int64(*p.Paga), Combina: *p.CombinaVariantes,
		GratisMayorPrecio: *p.Gratis == string(contrato.MayorPrecio),
	}
}

// lista devuelve lo apuntado, o una lista vacía si no vino.
func lista(ids *[]uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return *ids
}

func entero32(n *int) *int32 {
	if n == nil {
		return nil
	}
	n32 := int32(*n) // el contrato ya lo limitó a 100
	return &n32
}

func entero(n *int32) *int {
	if n == nil {
		return nil
	}
	i := int(*n)
	return &i
}

// porcentajeDe devuelve el de una promoción, o cero si no hay ninguna.
func porcentajeDe(p *promocion) decimal.Decimal {
	if p == nil {
		return decimal.Zero
	}
	return *p.Porcentaje
}
