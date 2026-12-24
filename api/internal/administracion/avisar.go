package administracion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
)

// Enviar manda un email. La de verdad la arma EnviarPorSMTP.
type Enviar func(ctx context.Context, e Email) error

// Avisar le manda un email a cada dueño cuya cuenta lleva 150 días vencida, antes
// de borrar sus datos (RN-28, ADR-0029). Con enviar en nil solo dice a quién le
// tocaría. Si se le pasan IDs, mira solo esos negocios.
func (a *Admin) Avisar(ctx context.Context, enviar Enviar, solo ...uuid.UUID) error {
	negocios, err := a.negocios(ctx, solo)
	if err != nil {
		return err
	}
	if enviar == nil {
		a.decir("falta SMTP_SERVIDOR: no se manda ningún email")
	}

	// Un error con un negocio no frena a los demás: se juntan y salen al final.
	var errores []error
	avisados := 0
	for _, n := range negocios {
		toca, err := tocaAvisar(n, a.Ahora)
		if err == nil && !toca {
			continue
		}
		if err == nil && enviar == nil {
			a.decir("%s: le toca el aviso", n.ID)
			continue
		}
		if err == nil {
			toca, err = a.avisarA(ctx, enviar, n.ID)
		}
		switch {
		case err != nil:
			a.decir("%s: no se pudo avisar", n.ID)
			errores = append(errores, fmt.Errorf("avisar a %s: %w", n.ID, err))
		case !toca:
			a.decir("%s: no hizo falta, cambió mientras corría el comando", n.ID)
		default:
			a.decir("%s: avisado", n.ID)
			avisados++
		}
	}
	a.decir("avisos mandados: %d", avisados)
	return errors.Join(errores...)
}

func tocaAvisar(n sqlcgen.Negocio, ahora time.Time) (bool, error) {
	zona, err := zonaDe(n.ZonaHoraria)
	if err != nil {
		return false, err
	}
	s := suscripcion(n)
	// Quien pidió la baja no está vencido: ya sabe que se borra.
	return s.Estado(ahora) == planes.Vencida && s.DiasVencida(ahora, zona) >= planes.DiasHastaAvisar && n.AvisoBorradoEn == nil, nil
}

// avisarA manda el email y lo anota. Vuelve a mirar el negocio con la fila
// bloqueada: puede haber contratado un plan desde que se armó la lista, y así
// tampoco se le avisa dos veces si el comando corre dos veces a la vez.
//
// Primero manda y después anota. Al revés, si el envío fallara, quedaría como
// avisado y se borrarían los datos de alguien que nunca se enteró.
func (a *Admin) avisarA(ctx context.Context, enviar Enviar, id uuid.UUID) (avisado bool, err error) {
	err = pgx.BeginFunc(ctx, a.BD, func(tx pgx.Tx) error {
		n, err := bloquear(ctx, tx, id)
		if err != nil {
			return err
		}
		if avisado, err = tocaAvisar(n, a.Ahora); err != nil || !avisado {
			return err
		}
		q := sqlcgen.New(tx)
		para, err := q.EmailDelDueno(ctx, id)
		if err != nil {
			return fmt.Errorf("buscar al dueño: %w", err)
		}
		e, err := avisoDeBorrado(n, para, a.Ahora)
		if err != nil {
			return err
		}
		if err := enviar(ctx, e); err != nil {
			// El servidor puede nombrar al destinatario, y esto termina en un log. No se
			// envuelve con %w: el original también lo tiene.
			return fmt.Errorf("mandar el email: %s", strings.ReplaceAll(err.Error(), para, "(el dueño)"))
		}
		if err := q.MarcarAviso(ctx, sqlcgen.MarcarAvisoParams{ID: id, Ahora: a.Ahora}); err != nil {
			return fmt.Errorf("anotar el aviso: %w", err)
		}
		return nil
	})
	return avisado && err == nil, err
}

func avisoDeBorrado(n sqlcgen.Negocio, para string, ahora time.Time) (Email, error) {
	zona, err := zonaDe(n.ZonaHoraria)
	if err != nil {
		return Email{}, err
	}
	n.AvisoBorradoEn = &ahora // la fecha que se promete ya cuenta los días desde este aviso
	cuando, _ := seBorraEn(n, ahora)
	// En una sola línea: el nombre va en el asunto.
	nombre := strings.Join(strings.Fields(n.Nombre), " ")

	return Email{
		Para:   para,
		Asunto: fmt.Sprintf("El %s se borran los datos de %s en Grizz", fecha(cuando, zona), nombre),
		Cuerpo: fmt.Sprintf(`Hola:

La cuenta de %[1]s en Grizz venció el %[2]s y no tiene un plan activo.

El %[3]s vamos a borrar todos sus datos: productos, stock, ventas, compras y
gastos. Después no los vas a poder recuperar.

Si querés guardarlos, entrá a Grizz con este email y exportalos: es gratis,
aunque la cuenta esté vencida.

Si querés seguir usando Grizz, entrá y elegí un plan antes de esa fecha. Tus
datos quedan como los dejaste.

Grizz
`, nombre, ultimoDia(suscripcion(n).Vence(), zona), fecha(cuando, zona)),
	}, nil
}
