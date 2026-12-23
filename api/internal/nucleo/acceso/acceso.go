// Package acceso decide si una persona puede hacer lo que pide en un negocio.
// Junta tres preguntas distintas, cada una con su error:
//
//   - ¿la cuenta está al día? Si no, solo se puede leer: 402.
//   - ¿su rol lo permite, y es su sucursal? 403.
//   - ¿el plan incluye esa función? 402.
//
// Todos los casos de uso entran por Leer o Escribir.
package acceso

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// Los roles, como están en la base.
const (
	Dueno     = "dueno"
	Encargado = "encargado"
	Empleado  = "empleado"
)

var (
	ErrSoloLectura = problema.Nuevo(http.StatusPaymentRequired, "solo_lectura",
		"la cuenta está en solo lectura: el dueño tiene que elegir un plan para seguir cargando")
	ErrFuncion      = problema.Nuevo(http.StatusPaymentRequired, "funcion_no_incluida", "tu plan no incluye esta función")
	ErrRol          = problema.Nuevo(http.StatusForbidden, "rol_no_permitido", "tu rol no permite hacer esto")
	ErrOtraSucursal = problema.Nuevo(http.StatusForbidden, "otra_sucursal", "solo podés trabajar en tu sucursal")
	errArchivada    = problema.Nuevo(http.StatusConflict, "sucursal_archivada", "esa sucursal está archivada")
	// ErrNoExiste también es la respuesta para lo que es de otro negocio: no se
	// distinguen a propósito.
	ErrNoExiste = problema.Nuevo(http.StatusNotFound, "no_existe", "no existe, o no es de este negocio")
)

// Guardia abre las transacciones de los casos de uso.
type Guardia struct{ BD *db.DB }

// Actor es la persona que hace el request, con todo lo que define qué puede hacer.
type Actor struct {
	db.Membresia
	NombreNegocio string
	Zona          *time.Location // la del negocio: define qué día y qué mes es
	// ResponsableInscripto separa el IVA para calcular la ganancia (RN-32).
	ResponsableInscripto bool
	Suscripcion          planes.Suscripcion
	Ahora                time.Time
}

// Leer corre fn con los datos del negocio a la vista. Anda siempre, también con
// la cuenta vencida.
func (g *Guardia) Leer(ctx context.Context, negocioID uuid.UUID, fn func(tx pgx.Tx, a Actor) error) error {
	quien, err := auth.DeContexto(ctx)
	if err != nil {
		return err
	}
	return g.BD.EnNegocio(ctx, quien, negocioID, func(tx pgx.Tx, m db.Membresia) error {
		n, err := sqlcgen.New(tx).DatosDelNegocio(ctx, negocioID)
		if err != nil {
			return fmt.Errorf("leer el negocio: %w", err)
		}
		zona, err := time.LoadLocation(n.ZonaHoraria)
		if err != nil {
			return fmt.Errorf("zona horaria del negocio: %w", err)
		}
		a := Actor{
			Membresia:            m,
			NombreNegocio:        n.Nombre,
			Zona:                 zona,
			ResponsableInscripto: n.CondicionIva == "responsable_inscripto",
			Suscripcion: planes.Suscripcion{
				PruebaHasta:           n.PruebaHasta,
				PlanVenceEn:           n.PlanVenceEn,
				BajaSolicitadaEn:      n.BajaSolicitadaEn,
				SucursalesContratadas: int(n.SucursalesContratadas),
			},
			Ahora: time.Now(),
		}
		if n.Plan != nil {
			a.Suscripcion.Plan = planes.Plan(*n.Plan)
		}
		return fn(tx, a)
	})
}

// Escribir es Leer para lo que cambia algo: con la cuenta en solo lectura
// devuelve ErrSoloLectura y fn no corre (RN-28).
//
// Las pocas escrituras que se permiten igual (elegir plan, revocar invitaciones,
// pedir y cancelar la baja) usan Leer, y son solo del dueño (ADR-0023).
func (g *Guardia) Escribir(ctx context.Context, negocioID uuid.UUID, fn func(tx pgx.Tx, a Actor) error) error {
	return g.Leer(ctx, negocioID, func(tx pgx.Tx, a Actor) error {
		if a.Suscripcion.SoloLectura(a.Ahora) {
			return ErrSoloLectura
		}
		return fn(tx, a)
	})
}

// EsDueno dice si es el dueño, que ve costos y trabaja en todas las sucursales.
func (a Actor) EsDueno() bool { return a.Rol == Dueno }

// ExigirRol devuelve ErrRol si la persona no tiene ninguno de esos roles.
func (a Actor) ExigirRol(roles ...string) error {
	if !slices.Contains(roles, a.Rol) {
		return ErrRol
	}
	return nil
}

// ExigirSucursal devuelve ErrOtraSucursal si no trabaja en esa sucursal.
func (a Actor) ExigirSucursal(id uuid.UUID) error {
	if !a.EsDueno() && *a.SucursalID != id {
		return ErrOtraSucursal
	}
	return nil
}

// Operar controla que se pueda cargar algo en una sucursal: que sea la de la
// persona, que exista y que no esté archivada. Va antes de toda escritura que
// recibe una sucursal.
func (a Actor) Operar(ctx context.Context, tx pgx.Tx, sucursalID uuid.UUID) error {
	if err := a.ExigirSucursal(sucursalID); err != nil {
		return err
	}
	archivada, err := sqlcgen.New(tx).SucursalParaOperar(ctx, sqlcgen.SucursalParaOperarParams{NegocioID: a.NegocioID, ID: sucursalID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNoExiste
	case err != nil:
		return fmt.Errorf("buscar la sucursal: %w", err)
	case archivada:
		return errArchivada
	}
	return nil
}

// FiltroSucursal dice de qué sucursal mostrar un listado. El dueño puede no
// elegir ninguna y ver todas (nil); los demás siempre ven solo la suya.
func (a Actor) FiltroSucursal(pedida *uuid.UUID) (*uuid.UUID, error) {
	if pedida == nil {
		return a.SucursalID, nil // nil en el dueño
	}
	return pedida, a.ExigirSucursal(*pedida)
}

// ExigirFuncion devuelve ErrFuncion si el plan no la incluye.
func (a Actor) ExigirFuncion(f planes.Funcion) error {
	if !a.Suscripcion.Puede(f, a.Ahora) {
		return ErrFuncion
	}
	return nil
}

// Hoy es la fecha de hoy en el negocio, como medianoche UTC: la misma forma en
// la que pgx lee y escribe una columna date.
func (a Actor) Hoy() time.Time {
	anio, mes, dia := a.Ahora.In(a.Zona).Date()
	return time.Date(anio, mes, dia, 0, 0, 0, 0, time.UTC)
}

// LimitesDelDia devuelve cuándo empieza y cuándo termina un día del negocio. El
// fin no está incluido: es el comienzo del día siguiente.
func (a Actor) LimitesDelDia(fecha time.Time) (desde, hasta time.Time) {
	anio, mes, dia := fecha.Date()
	return time.Date(anio, mes, dia, 0, 0, 0, 0, a.Zona), time.Date(anio, mes, dia+1, 0, 0, 0, 0, a.Zona)
}

// LimitesDelMes es LimitesDelDia para el mes de t, en la zona del negocio.
func (a Actor) LimitesDelMes(t time.Time) (desde, hasta time.Time) {
	anio, mes, _ := t.In(a.Zona).Date()
	return time.Date(anio, mes, 1, 0, 0, 0, 0, a.Zona), time.Date(anio, mes+1, 1, 0, 0, 0, 0, a.Zona)
}
