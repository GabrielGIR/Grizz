// Package administracion tiene las tareas de grizz-admin: activar planes, avisar
// antes de borrar una cuenta y borrarla.
//
// Se conecta como app_migraciones, que saltea RLS y puede borrar. Por eso nada de
// esto se alcanza desde la API (ADR-0018).
package administracion

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
)

// diasDesdeElAviso es cuánto tiene el dueño para reaccionar después del email.
const diasDesdeElAviso = planes.DiasHastaBorrar - planes.DiasHastaAvisar

var errNoExiste = errors.New("no hay ningún negocio con ese ID")

// Admin corre las tareas.
type Admin struct {
	BD     *pgxpool.Pool
	Salida io.Writer // donde cuenta lo que va haciendo
	// Cuentas recibe las que hay que borrar a mano en Auth0. En nil van a Salida.
	Cuentas io.Writer
	Ahora   time.Time
}

func (a *Admin) decir(formato string, args ...any) {
	_, _ = fmt.Fprintf(a.Salida, formato+"\n", args...)
}

// negocios trae todos, o solo los de la lista si tiene alguno.
func (a *Admin) negocios(ctx context.Context, solo []uuid.UUID) ([]sqlcgen.Negocio, error) {
	todos, err := sqlcgen.New(a.BD).Negocios(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar los negocios: %w", err)
	}
	if len(solo) == 0 {
		return todos, nil
	}
	return slices.DeleteFunc(todos, func(n sqlcgen.Negocio) bool { return !slices.Contains(solo, n.ID) }), nil
}

// bloquear lee un negocio y no deja que nadie lo cambie hasta el final de la
// transacción.
func bloquear(ctx context.Context, tx pgx.Tx, id uuid.UUID) (sqlcgen.Negocio, error) {
	n, err := sqlcgen.New(tx).BloquearNegocio(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, errNoExiste
	}
	if err != nil {
		return n, fmt.Errorf("bloquear el negocio: %w", err)
	}
	return n, nil
}

func suscripcion(n sqlcgen.Negocio) planes.Suscripcion {
	s := planes.Suscripcion{
		PruebaHasta:           n.PruebaHasta,
		PlanVenceEn:           n.PlanVenceEn,
		BajaSolicitadaEn:      n.BajaSolicitadaEn,
		SucursalesContratadas: int(n.SucursalesContratadas),
	}
	if n.Plan != nil {
		s.Plan = planes.Plan(*n.Plan)
	}
	return s
}

// seBorraEn dice desde cuándo se pueden borrar los datos de un negocio. Una cuenta
// vencida tiene además 30 días desde el aviso: si el email salió tarde, el borrado
// se corre. hay es false si la cuenta está al día, o vencida y sin avisar.
func seBorraEn(n sqlcgen.Negocio, ahora time.Time) (cuando time.Time, hay bool) {
	s := suscripcion(n)
	cuando, hay = s.SeBorraEn(ahora)
	if s.Estado(ahora) != planes.Vencida {
		return cuando, hay
	}
	if n.AvisoBorradoEn == nil {
		return time.Time{}, false
	}
	if minimo := n.AvisoBorradoEn.AddDate(0, 0, diasDesdeElAviso); minimo.After(cuando) {
		cuando = minimo
	}
	return cuando, true
}

func zonaDe(nombre string) (*time.Location, error) {
	zona, err := time.LoadLocation(nombre)
	if err != nil {
		return nil, fmt.Errorf("zona horaria del negocio: %w", err)
	}
	return zona, nil
}

// fecha escribe un momento como el día del negocio en el que cae.
func fecha(t time.Time, zona *time.Location) string { return t.In(zona).Format("02/01/2006") }

// ultimoDia es la fecha de un vencimiento como la dice una persona: lo que vence
// a las 0:00 del 1 de julio rige hasta el 30 de junio.
func ultimoDia(vence time.Time, zona *time.Location) string {
	return fecha(vence.Add(-time.Nanosecond), zona)
}
