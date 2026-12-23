package negocios

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errBajaPedida = problema.Nuevo(http.StatusConflict, "baja_pedida",
		"pediste la baja de la cuenta: cancelá la baja primero")
	errCantidadSucursales = problema.Nuevo(http.StatusUnprocessableEntity, "sucursales_del_plan",
		"ese plan no admite sucursales extra: elegí una sola u otro plan")
	errNoEntra = problema.Nuevo(http.StatusConflict, "no_entra_en_el_plan",
		"lo que queda no entra en el plan que elegiste: marcá más sucursales para archivar o más gente para dar de baja")
)

// VerPermisos atiende GET /v1/me/permisos. Es para todos los roles: con esto la
// app decide qué mostrar con candado.
func (m *Manejador) VerPermisos(ctx context.Context, p contrato.VerPermisosRequestObject) (contrato.VerPermisosResponseObject, error) {
	var permisos contrato.Permisos
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) (err error) {
		permisos, err = verPermisos(ctx, sqlcgen.New(tx), a)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.VerPermisos200JSONResponse(permisos), nil
}

// ElegirPlan atiende POST /v1/plan/eleccion (CU-22). Deja anotado el plan, que
// empieza a regir cuando el administrador registra el pago. Las sucursales y los
// miembros que sobran, en cambio, se sacan en el momento.
//
// Usa Leer porque es la salida de una cuenta vencida (ADR-0023).
func (m *Manejador) ElegirPlan(ctx context.Context, p contrato.ElegirPlanRequestObject) (contrato.ElegirPlanResponseObject, error) {
	var permisos contrato.Permisos
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		plan := planes.Plan(p.Body.Plan)
		if err := exigirCantidad(plan, p.Body.Sucursales); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		s, err := bloquear(ctx, q, a.NegocioID)
		if err != nil {
			return err
		}
		if s.BajaSolicitadaEn != nil {
			return errBajaPedida
		}

		// Se saca lo pedido y después se mira qué quedó. Si no entra, el error
		// deshace todo: no hace falta calcularlo antes.
		//
		// Las sucursales se archivan con su stock, que vuelve si se desarchivan
		// (RN-08): con la cuenta vencida no hay forma de transferirlo.
		sucursales := sinRepetir(p.Body.ArchivarSucursales)
		if err := bloquearSucursales(ctx, q, a.NegocioID, sucursales); err != nil {
			return err
		}
		if err := archivar(ctx, q, a.NegocioID, sucursales); err != nil {
			return err
		}
		if _, err := darDeBaja(ctx, q, a.NegocioID, sinRepetir(p.Body.DarDeBaja)); err != nil {
			return err
		}
		sobra, err := queSobra(ctx, q, a.NegocioID, plan, p.Body.Sucursales)
		if err != nil {
			return err
		}
		if len(sobra) > 0 {
			return errNoEntra.ConLista(sobra)
		}

		cantidad := int32(p.Body.Sucursales) // el contrato la limita a 50
		err = q.ElegirPlan(ctx, sqlcgen.ElegirPlanParams{
			ID: a.NegocioID, PlanElegido: (*string)(&plan), SucursalesElegidas: &cantidad,
		})
		if err != nil {
			return fmt.Errorf("elegir el plan: %w", err)
		}
		a.Suscripcion = s
		permisos, err = verPermisos(ctx, q, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.ElegirPlan200JSONResponse(permisos), nil
}

// PedirBaja atiende POST /v1/plan/baja (RN-30).
func (m *Manejador) PedirBaja(ctx context.Context, p contrato.PedirBajaRequestObject) (contrato.PedirBajaResponseObject, error) {
	var permisos contrato.Permisos
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		desde, err := q.PedirBaja(ctx, a.NegocioID)
		if err != nil {
			return fmt.Errorf("pedir la baja: %w", err)
		}
		a.Suscripcion.BajaSolicitadaEn = desde
		permisos, err = verPermisos(ctx, q, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.PedirBaja200JSONResponse(permisos), nil
}

// CancelarBaja atiende POST /v1/plan/baja/cancelar.
func (m *Manejador) CancelarBaja(ctx context.Context, p contrato.CancelarBajaRequestObject) (contrato.CancelarBajaResponseObject, error) {
	var permisos contrato.Permisos
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		if err := q.CancelarBaja(ctx, a.NegocioID); err != nil {
			return fmt.Errorf("cancelar la baja: %w", err)
		}
		a.Suscripcion.BajaSolicitadaEn = nil
		var err error
		permisos, err = verPermisos(ctx, q, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CancelarBaja200JSONResponse(permisos), nil
}

func verPermisos(ctx context.Context, q *sqlcgen.Queries, a acceso.Actor) (contrato.Permisos, error) {
	uso, err := q.Uso(ctx, a.NegocioID)
	if err != nil {
		return contrato.Permisos{}, fmt.Errorf("contar el uso: %w", err)
	}
	elegido, err := q.PlanElegido(ctx, a.NegocioID)
	if err != nil {
		return contrato.Permisos{}, fmt.Errorf("leer el plan elegido: %w", err)
	}
	s := a.Suscripcion
	maximo, _ := s.MaxUsuarios(a.Ahora) // sin límite ya es 0, como en el contrato
	permisos := contrato.Permisos{
		Rol:          contrato.Rol(a.Rol),
		SucursalId:   a.SucursalID,
		Estado:       contrato.EstadoCuenta(s.Estado(a.Ahora)),
		SoloLectura:  s.SoloLectura(a.Ahora),
		Plan:         planONulo(s.Plan),
		PlanEfectivo: planONulo(s.PlanEfectivo(a.Ahora)),
		PruebaHasta:  s.PruebaHasta,
		PlanVenceEn:  s.PlanVenceEn,
		Funciones:    []contrato.Funcion{},
		Limites:      contrato.Limites{Sucursales: s.MaxSucursales(a.Ahora), Usuarios: maximo},
		Uso:          contrato.Limites{Sucursales: int(uso.Sucursales), Usuarios: int(uso.Usuarios)},
	}
	for _, f := range s.Funciones(a.Ahora) {
		permisos.Funciones = append(permisos.Funciones, contrato.Funcion(f))
	}
	if cuando, hay := s.SeBorraEn(a.Ahora); hay {
		permisos.SeBorraEn = &cuando
	}
	if elegido.PlanElegido != nil { // la base exige que estén los tres o ninguno
		permisos.PlanElegido = &contrato.PlanElegido{
			Plan: contrato.Plan(*elegido.PlanElegido), Sucursales: int(*elegido.SucursalesElegidas), ElegidoEn: *elegido.PlanElegidoEn,
		}
	}
	return permisos, nil
}

// planONulo convierte "", que es no tener plan, en null.
func planONulo(p planes.Plan) *contrato.Plan {
	if p == "" {
		return nil
	}
	plan := contrato.Plan(p)
	return &plan
}

// exigirCantidad controla que ese plan se pueda contratar con esas sucursales.
func exigirCantidad(plan planes.Plan, sucursales int) error {
	incluidas, extra := plan.Sucursales()
	if sucursales < incluidas {
		return errCantidadSucursales.ConDetalle(fmt.Sprintf("ese plan incluye %d sucursales: elegí %d o más", incluidas, incluidas))
	}
	if sucursales > incluidas && !extra {
		return errCantidadSucursales
	}
	return nil
}

// queSobra dice, una cosa por renglón, por qué lo que hay no entra en el plan
// elegido (RN-29). Vacío, entra.
func queSobra(ctx context.Context, q *sqlcgen.Queries, negocioID uuid.UUID, plan planes.Plan, maximo int) ([]string, error) {
	abiertas, err := q.ListarSucursales(ctx, sqlcgen.ListarSucursalesParams{NegocioID: negocioID})
	if err != nil {
		return nil, fmt.Errorf("listar las sucursales: %w", err)
	}
	equipo, err := q.Equipo(ctx, negocioID)
	if err != nil {
		return nil, fmt.Errorf("listar al equipo: %w", err)
	}
	var sobra, sucursales, miembros []string
	abierta := map[uuid.UUID]bool{}
	for _, s := range abiertas {
		abierta[s.ID] = true
		sucursales = append(sucursales, s.Nombre)
	}
	for _, e := range equipo {
		if e.Rol == acceso.Dueno {
			continue
		}
		miembros = append(miembros, e.Nombre)
		if !abierta[*e.SucursalID] {
			sobra = append(sobra, e.Nombre+" trabaja en una sucursal que se archiva: dale de baja también")
		}
	}
	if len(sucursales) == 0 {
		sobra = append(sobra, "tiene que quedar al menos una sucursal abierta")
	}
	if len(sucursales) > maximo {
		sobra = append(sobra, fmt.Sprintf("quedan %d sucursales y elegiste %d: %s", len(sucursales), maximo, strings.Join(sucursales, ", ")))
	}
	if tope, limitado := plan.MaxUsuarios(); limitado && len(miembros) > tope {
		sobra = append(sobra, fmt.Sprintf("quedan %d usuarios y el plan permite %d: %s", len(miembros), tope, strings.Join(miembros, ", ")))
	}
	return sobra, nil
}

// sinRepetir ordena los IDs y saca los repetidos.
func sinRepetir(ids *[]uuid.UUID) []uuid.UUID {
	if ids == nil {
		return nil
	}
	ordenados := slices.SortedFunc(slices.Values(*ids), func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(ordenados)
}
