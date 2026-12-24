package negocios

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/ids"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errSinLugar = problema.Nuevo(http.StatusPaymentRequired, "limite_sucursales",
		"ya usás todas tus sucursales: para sumar otra, pedí una sucursal extra")
	errUltimaSucursal = problema.Nuevo(http.StatusConflict, "ultima_sucursal",
		"es la única sucursal abierta: abrí otra antes de archivarla")
	errConStock = problema.Nuevo(http.StatusConflict, "sucursal_con_stock",
		"todavía tiene stock: pasalo a otra sucursal o ajustalo a cero antes de archivarla")
	errConMiembros = problema.Nuevo(http.StatusConflict, "sucursal_con_miembros",
		"todavía trabaja gente en esta sucursal: dala de baja antes de archivarla")
)

// ListarSucursales atiende GET /v1/sucursales. El encargado también las ve todas:
// necesita saber a cuáles puede mandar mercadería (CU-10).
func (m *Manejador) ListarSucursales(ctx context.Context, p contrato.ListarSucursalesRequestObject) (contrato.ListarSucursalesResponseObject, error) {
	var respuesta contrato.ListarSucursales200JSONResponse
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		filtro := sqlcgen.ListarSucursalesParams{NegocioID: a.NegocioID}
		if p.Params.Archivadas != nil && *p.Params.Archivadas {
			if err := a.ExigirRol(acceso.Dueno); err != nil {
				return err
			}
			filtro.Archivadas = true
		}
		if a.Rol == acceso.Empleado {
			filtro.SucursalID = a.SucursalID
		}
		filas, err := sqlcgen.New(tx).ListarSucursales(ctx, filtro)
		if err != nil {
			return fmt.Errorf("listar las sucursales: %w", err)
		}
		respuesta = make(contrato.ListarSucursales200JSONResponse, 0, len(filas))
		for _, f := range filas {
			respuesta = append(respuesta, aSucursal(sqlcgen.VerSucursalRow(f)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// CrearSucursal atiende POST /v1/sucursales.
func (m *Manejador) CrearSucursal(ctx context.Context, p contrato.CrearSucursalRequestObject) (contrato.CrearSucursalResponseObject, error) {
	sucursal, err := m.cambiarSucursales(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor, s planes.Suscripcion) (contrato.Sucursal, error) {
		q := sqlcgen.New(tx)
		nombre, err := limpiar(p.Body.Nombre)
		if err != nil {
			return contrato.Sucursal{}, err
		}
		if p.Body.Id != nil {
			ya, err := verSucursal(ctx, q, a.NegocioID, *p.Body.Id)
			if err == nil && ya.Nombre != nombre {
				return ya, acceso.ErrOtroContenido
			}
			if !errors.Is(err, acceso.ErrNoExiste) {
				return ya, err // es el mismo pedido, repetido, o falló
			}
		}
		id, err := ids.Nuevo(p.Body.Id, a.Ahora)
		if err != nil {
			return contrato.Sucursal{}, err
		}
		if err := exigirLugar(ctx, q, a.NegocioID, s, a.Ahora); err != nil {
			return contrato.Sucursal{}, err
		}
		if p.Body.CopiarPreciosDe != nil {
			// Se controla acá porque copiar los de una que no existe no falla: no
			// copia ninguno.
			if _, err := verSucursal(ctx, q, a.NegocioID, *p.Body.CopiarPreciosDe); err != nil {
				return contrato.Sucursal{}, err
			}
		}
		if err := abrirSucursal(ctx, q, a.NegocioID, id, a.UsuarioID, nombre); err != nil {
			return contrato.Sucursal{}, err
		}
		if p.Body.CopiarPreciosDe != nil {
			if err := m.Inventario.CopiarPrecios(ctx, tx, a.NegocioID, *p.Body.CopiarPreciosDe, id); err != nil {
				return contrato.Sucursal{}, err
			}
		}
		return verSucursal(ctx, q, a.NegocioID, id)
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearSucursal201JSONResponse(sucursal), nil
}

// RenombrarSucursal atiende PATCH /v1/sucursales/{id}.
func (m *Manejador) RenombrarSucursal(ctx context.Context, p contrato.RenombrarSucursalRequestObject) (contrato.RenombrarSucursalResponseObject, error) {
	var sucursal contrato.Sucursal
	err := m.Acceso.Escribir(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		nombre, err := limpiar(p.Body.Nombre)
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		if err := q.RenombrarSucursal(ctx, sqlcgen.RenombrarSucursalParams{NegocioID: a.NegocioID, ID: p.Id, Nombre: nombre}); err != nil {
			return fmt.Errorf("renombrar la sucursal: %w", err)
		}
		sucursal, err = verSucursal(ctx, q, a.NegocioID, p.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.RenombrarSucursal200JSONResponse(sucursal), nil
}

// ArchivarSucursal atiende POST /v1/sucursales/{id}/archivar (RN-08).
func (m *Manejador) ArchivarSucursal(ctx context.Context, p contrato.ArchivarSucursalRequestObject) (contrato.ArchivarSucursalResponseObject, error) {
	sucursal, err := m.cambiarSucursales(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor, _ planes.Suscripcion) (contrato.Sucursal, error) {
		q := sqlcgen.New(tx)
		ids := []uuid.UUID{p.Id}
		if err := bloquearSucursales(ctx, q, a.NegocioID, ids); err != nil {
			return contrato.Sucursal{}, err
		}
		sucursal, err := verSucursal(ctx, q, a.NegocioID, p.Id)
		if err != nil || sucursal.Archivada {
			return sucursal, err
		}
		if err := m.exigirVacia(ctx, tx, a.NegocioID, p.Id); err != nil {
			return contrato.Sucursal{}, err
		}
		if err := archivar(ctx, q, a.NegocioID, ids); err != nil {
			return contrato.Sucursal{}, err
		}
		return verSucursal(ctx, q, a.NegocioID, p.Id)
	})
	if err != nil {
		return nil, err
	}
	return contrato.ArchivarSucursal200JSONResponse(sucursal), nil
}

// DesarchivarSucursal atiende POST /v1/sucursales/{id}/desarchivar.
func (m *Manejador) DesarchivarSucursal(ctx context.Context, p contrato.DesarchivarSucursalRequestObject) (contrato.DesarchivarSucursalResponseObject, error) {
	sucursal, err := m.cambiarSucursales(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor, s planes.Suscripcion) (contrato.Sucursal, error) {
		q := sqlcgen.New(tx)
		sucursal, err := verSucursal(ctx, q, a.NegocioID, p.Id)
		if err != nil || !sucursal.Archivada {
			return sucursal, err
		}
		if err := exigirLugar(ctx, q, a.NegocioID, s, a.Ahora); err != nil {
			return contrato.Sucursal{}, err
		}
		if err := q.DesarchivarSucursal(ctx, sqlcgen.DesarchivarSucursalParams{NegocioID: a.NegocioID, ID: p.Id}); err != nil {
			return contrato.Sucursal{}, fmt.Errorf("desarchivar la sucursal: %w", err)
		}
		if err := m.Inventario.VolverAUsar(ctx, tx, a.NegocioID, p.Id); err != nil {
			return contrato.Sucursal{}, err
		}
		return verSucursal(ctx, q, a.NegocioID, p.Id)
	})
	if err != nil {
		return nil, err
	}
	return contrato.DesarchivarSucursal200JSONResponse(sucursal), nil
}

// cambiarSucursales corre fn para el dueño, con el negocio bloqueado: abrir,
// archivar y desarchivar dependen de cuántas hay.
func (m *Manejador) cambiarSucursales(ctx context.Context, negocioID uuid.UUID, fn func(pgx.Tx, acceso.Actor, planes.Suscripcion) (contrato.Sucursal, error)) (sucursal contrato.Sucursal, err error) {
	err = m.Acceso.Escribir(ctx, negocioID, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		s, err := bloquear(ctx, sqlcgen.New(tx), a.NegocioID)
		if err != nil {
			return err
		}
		sucursal, err = fn(tx, a, s)
		return err
	})
	return sucursal, err
}

// exigirLugar devuelve errSinLugar si no entra una sucursal más (RN-33).
func exigirLugar(ctx context.Context, q *sqlcgen.Queries, negocioID uuid.UUID, s planes.Suscripcion, ahora time.Time) error {
	uso, err := q.Uso(ctx, negocioID)
	if err != nil {
		return fmt.Errorf("contar las sucursales: %w", err)
	}
	if int(uso.Sucursales) < s.MaxSucursales(ahora) {
		return nil
	}
	if _, extra := s.PlanEfectivo(ahora).Sucursales(); !extra {
		return errSinLugar.ConDetalle("tu plan no admite más sucursales: para sumar otra, pasá a uno más grande")
	}
	return errSinLugar
}

// exigirVacia controla que una sucursal se pueda archivar: que no sea la última,
// que no tenga stock y que no trabaje nadie.
func (m *Manejador) exigirVacia(ctx context.Context, tx pgx.Tx, negocioID, id uuid.UUID) error {
	q := sqlcgen.New(tx)
	uso, err := q.Uso(ctx, negocioID)
	if err != nil {
		return fmt.Errorf("contar las sucursales: %w", err)
	}
	if uso.Sucursales <= 1 {
		return errUltimaSucursal
	}
	hay, err := m.Inventario.HayStock(ctx, tx, negocioID, id)
	if err != nil {
		return err
	}
	if hay {
		return errConStock
	}
	equipo, err := q.Equipo(ctx, negocioID)
	if err != nil {
		return fmt.Errorf("buscar al equipo: %w", err)
	}
	var nombres []string
	for _, e := range equipo {
		if e.SucursalID != nil && *e.SucursalID == id {
			nombres = append(nombres, e.Nombre)
		}
	}
	if len(nombres) > 0 {
		return errConMiembros.ConLista(nombres)
	}
	return nil
}

// abrirSucursal la crea con el número que sigue y sus comprobantes en cero.
func abrirSucursal(ctx context.Context, q *sqlcgen.Queries, negocioID, id, usuarioID uuid.UUID, nombre string) error {
	err := q.CrearSucursal(ctx, sqlcgen.CrearSucursalParams{ID: id, NegocioID: negocioID, Nombre: nombre, CreadoPor: usuarioID})
	if _, repetido := db.Repetido(err); repetido {
		return acceso.ErrRepetido
	}
	if err != nil {
		return fmt.Errorf("crear la sucursal: %w", err)
	}
	if err := q.CrearContadores(ctx, sqlcgen.CrearContadoresParams{NegocioID: negocioID, SucursalID: id}); err != nil {
		return fmt.Errorf("crear los contadores: %w", err)
	}
	return nil
}

// bloquearSucursales espera a que termine lo que se está cargando en ellas.
// Devuelve ErrNoExiste si falta alguna. No admite IDs repetidos.
func bloquearSucursales(ctx context.Context, q *sqlcgen.Queries, negocioID uuid.UUID, ids []uuid.UUID) error {
	bloqueadas, err := q.BloquearSucursales(ctx, sqlcgen.BloquearSucursalesParams{NegocioID: negocioID, Ids: ids})
	if err != nil {
		return fmt.Errorf("bloquear las sucursales: %w", err)
	}
	if len(bloqueadas) < len(ids) {
		return acceso.ErrNoExiste
	}
	return nil
}

// archivar las archiva y revoca sus invitaciones, que ya no llevan a ningún lado.
// Tienen que estar bloqueadas.
func archivar(ctx context.Context, q *sqlcgen.Queries, negocioID uuid.UUID, ids []uuid.UUID) error {
	if err := q.ArchivarSucursales(ctx, sqlcgen.ArchivarSucursalesParams{NegocioID: negocioID, Ids: ids}); err != nil {
		return fmt.Errorf("archivar las sucursales: %w", err)
	}
	if err := q.RevocarInvitacionesDe(ctx, sqlcgen.RevocarInvitacionesDeParams{NegocioID: negocioID, Sucursales: ids}); err != nil {
		return fmt.Errorf("revocar las invitaciones: %w", err)
	}
	return nil
}

func verSucursal(ctx context.Context, q *sqlcgen.Queries, negocioID, id uuid.UUID) (contrato.Sucursal, error) {
	s, err := q.VerSucursal(ctx, sqlcgen.VerSucursalParams{NegocioID: negocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Sucursal{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Sucursal{}, fmt.Errorf("leer la sucursal: %w", err)
	}
	return aSucursal(s), nil
}

func aSucursal(s sqlcgen.VerSucursalRow) contrato.Sucursal {
	return contrato.Sucursal{Id: s.ID, Nombre: s.Nombre, Numero: int(s.Numero), Archivada: s.Archivada}
}
