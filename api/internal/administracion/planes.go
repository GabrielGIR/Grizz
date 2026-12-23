package administracion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
)

// Pago es lo que contrató un negocio.
type Pago struct {
	NegocioID uuid.UUID
	Plan      planes.Plan
	Vence     string // AAAA-MM-DD: el último día pago
	// Sucursales son las contratadas en total. Con 0 quedan las que eligió el
	// dueño o, si no eligió ese plan, las que ya incluye.
	Sucursales int32
}

// ActivarPlan registra un pago: termina la prueba y deja el plan hasta el final
// del día en que vence, en la zona del negocio (CU-22, RN-33).
func (a *Admin) ActivarPlan(ctx context.Context, p Pago) error {
	if !slices.Contains([]planes.Plan{planes.Basico, planes.Pro, planes.Avanzado}, p.Plan) {
		return fmt.Errorf("no existe el plan %q: puede ser basico, pro o avanzado", p.Plan)
	}

	var antes, despues string
	err := pgx.BeginFunc(ctx, a.BD, func(tx pgx.Tx) error {
		n, err := bloquear(ctx, tx, p.NegocioID)
		if err != nil {
			return err
		}
		zona, err := zonaDe(n.ZonaHoraria)
		if err != nil {
			return err
		}
		if n.BajaSolicitadaEn != nil {
			return fmt.Errorf("el dueño pidió la baja el %s: primero la tiene que cancelar desde la app", fecha(*n.BajaSolicitadaEn, zona))
		}
		dia, err := time.ParseInLocation(time.DateOnly, p.Vence, zona)
		if err != nil {
			return fmt.Errorf("el vencimiento %q no es una fecha: va como 2027-01-31", p.Vence)
		}
		vence := dia.AddDate(0, 0, 1) // las 0:00 del día siguiente
		if !vence.After(a.Ahora) {
			return fmt.Errorf("el vencimiento %s ya pasó", p.Vence)
		}

		nueva := planes.Suscripcion{Plan: p.Plan, PlanVenceEn: &vence, SucursalesContratadas: int(p.Sucursales)}
		if p.Sucursales == 0 && n.PlanElegido != nil && planes.Plan(*n.PlanElegido) == p.Plan {
			nueva.SucursalesContratadas = int(*n.SucursalesElegidas)
		}
		// Un plan puede no admitir extras o incluir más que las pedidas.
		contratadas := nueva.MaxSucursales(a.Ahora)
		if p.Sucursales != 0 && int(p.Sucursales) != contratadas {
			return fmt.Errorf("el plan %s no se puede activar con -sucursales %d: van %d", p.Plan, p.Sucursales, contratadas)
		}

		if err := entra(ctx, tx, n.ID, nueva, a.Ahora); err != nil {
			return err
		}
		if antes, err = a.describir(ctx, tx, n); err != nil {
			return err
		}
		n, err = sqlcgen.New(tx).ActivarPlan(ctx, sqlcgen.ActivarPlanParams{
			ID: n.ID, Ahora: a.Ahora, Plan: string(p.Plan), Vence: vence, Sucursales: int32(contratadas),
		})
		if err != nil {
			return fmt.Errorf("guardar el plan: %w", err)
		}
		despues, err = a.describir(ctx, tx, n)
		return err
	})
	if err != nil {
		return err
	}
	a.decir("Antes:\n%s\n\nDespués:\n%s", antes, despues)
	return nil
}

// entra controla que las sucursales y las personas que ya hay no pasen los límites
// de esa suscripción (RN-29).
func entra(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID, s planes.Suscripcion, ahora time.Time) error {
	q := sqlcgen.New(tx)
	sucursales, err := q.SucursalesActivas(ctx, negocioID)
	if err != nil {
		return fmt.Errorf("contar las sucursales: %w", err)
	}
	miembros, err := q.MiembrosActivos(ctx, negocioID)
	if err != nil {
		return fmt.Errorf("contar los miembros: %w", err)
	}

	var sobra []string
	if maximo := s.MaxSucursales(ahora); len(sucursales) > maximo {
		sobra = append(sobra, fmt.Sprintf("tiene %d sucursales activas y entran %d (%q)", len(sucursales), maximo, sucursales))
	}
	if maximo, limitado := s.MaxUsuarios(ahora); limitado && len(miembros) > maximo {
		sobra = append(sobra, fmt.Sprintf("tiene %d personas además del dueño y entran %d (%q)", len(miembros), maximo, miembros))
	}
	if len(sobra) > 0 {
		return fmt.Errorf("no entra en el plan %s: %s. El dueño tiene que elegir el plan de nuevo en la app y marcar qué archiva y a quién da de baja; si pagó sucursales extra, activalo con -sucursales",
			s.Plan, strings.Join(sobra, "; "))
	}
	return nil
}

// Pendientes lista los planes elegidos que falta cobrar y activar.
func (a *Admin) Pendientes(ctx context.Context) error {
	filas, err := sqlcgen.New(a.BD).Pendientes(ctx)
	if err != nil {
		return fmt.Errorf("listar los planes elegidos: %w", err)
	}
	if len(filas) == 0 {
		a.decir("no hay planes para activar")
		return nil
	}
	for _, f := range filas {
		zona, err := zonaDe(f.ZonaHoraria)
		if err != nil {
			return err
		}
		// %q y no %s: el nombre lo escribe el dueño, y con un salto de línea podría
		// inventar una fila.
		a.decir("%s  %q  %s\n  eligió %s con %d sucursales el %s", f.ID, f.Nombre, f.Email, f.Plan, f.Sucursales, fecha(f.Desde, zona))
	}
	return nil
}

// Estado muestra cómo está un negocio, sin cambiar nada.
func (a *Admin) Estado(ctx context.Context, negocioID uuid.UUID) error {
	n, err := sqlcgen.New(a.BD).Negocio(ctx, negocioID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoExiste
	}
	if err != nil {
		return fmt.Errorf("buscar el negocio: %w", err)
	}
	texto, err := a.describir(ctx, a.BD, n)
	if err != nil {
		return err
	}
	a.decir("%s", texto)
	return nil
}

func (a *Admin) describir(ctx context.Context, bd sqlcgen.DBTX, n sqlcgen.Negocio) (string, error) {
	zona, err := zonaDe(n.ZonaHoraria)
	if err != nil {
		return "", err
	}
	q := sqlcgen.New(bd)
	email, err := q.EmailDelDueno(ctx, n.ID)
	if err != nil {
		return "", fmt.Errorf("buscar al dueño: %w", err)
	}
	sucursales, err := q.SucursalesActivas(ctx, n.ID)
	if err != nil {
		return "", fmt.Errorf("contar las sucursales: %w", err)
	}
	miembros, err := q.MiembrosActivos(ctx, n.ID)
	if err != nil {
		return "", fmt.Errorf("contar los miembros: %w", err)
	}

	s := suscripcion(n)
	plan := "ninguno"
	if n.Plan != nil {
		plan = fmt.Sprintf("%s hasta el %s", *n.Plan, ultimoDia(*n.PlanVenceEn, zona))
	}
	elegido := "nada"
	if n.PlanElegido != nil {
		elegido = fmt.Sprintf("%s con %d sucursales, el %s", *n.PlanElegido, *n.SucursalesElegidas, fecha(*n.PlanElegidoEn, zona))
	}
	personas := "sin límite"
	if maximo, limitado := s.MaxUsuarios(a.Ahora); limitado {
		personas = fmt.Sprintf("de %d", maximo)
	}

	var t strings.Builder
	fmt.Fprintf(&t, "  negocio     %q (%s)\n", n.Nombre, n.ID)
	fmt.Fprintf(&t, "  dueño       %s\n", email)
	fmt.Fprintf(&t, "  estado      %s\n", s.Estado(a.Ahora))
	fmt.Fprintf(&t, "  prueba      hasta el %s\n", ultimoDia(n.PruebaHasta, zona))
	fmt.Fprintf(&t, "  plan        %s\n", plan)
	fmt.Fprintf(&t, "  elegido     %s\n", elegido)
	fmt.Fprintf(&t, "  sucursales  %d de %d\n", len(sucursales), s.MaxSucursales(a.Ahora))
	fmt.Fprintf(&t, "  personas    %d %s\n", len(miembros), personas)
	if n.AvisoBorradoEn != nil {
		fmt.Fprintf(&t, "  avisado     el %s\n", fecha(*n.AvisoBorradoEn, zona))
	}
	if cuando, hay := seBorraEn(n, a.Ahora); hay {
		fmt.Fprintf(&t, "  se borra    desde el %s\n", fecha(cuando, zona))
	}
	return strings.TrimSuffix(t.String(), "\n"), nil
}
