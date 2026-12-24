package administracion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
)

// Purgar borra los negocios que ya cumplieron su plazo (RN-28, RN-30). Sin
// confirmar solo dice cuáles. Si se le pasan IDs, mira solo esos negocios.
//
// La salida no nombra a nadie: corre en GitHub Actions, y el log quedaría con los
// datos que se acaban de borrar (ADR-0018, ADR-0027).
func (a *Admin) Purgar(ctx context.Context, confirmar bool, solo ...uuid.UUID) error {
	negocios, err := a.negocios(ctx, solo)
	if err != nil {
		return err
	}

	// Un error con un negocio no frena a los demás: se juntan y salen al final.
	var errores []error
	borrados := 0
	for _, n := range negocios {
		borrar, motivo := hayQueBorrar(n, a.Ahora)
		switch {
		case motivo == "":
			continue
		case !borrar:
			a.decir("%s: no se borra, %s", n.ID, motivo)
			continue
		case !confirmar:
			a.decir("%s: se borraría, %s", n.ID, motivo)
			continue
		}

		borrado, subs, err := a.borrar(ctx, n.ID)
		if err != nil {
			a.decir("%s: no se pudo borrar", n.ID)
			errores = append(errores, fmt.Errorf("borrar %s: %w", n.ID, err))
			continue
		}
		if !borrado {
			a.decir("%s: no se borra, cambió mientras corría la purga", n.ID)
			continue
		}
		borrados++
		a.decir("%s: borrado, %s", n.ID, motivo)
		// Se dice enseguida y no al final: ya no están en la base, y si el comando
		// se corta no habría de dónde sacarlos.
		if err := a.anotarCuentas(subs); err != nil {
			errores = append(errores, err)
		}
	}
	if !confirmar {
		a.decir("no se borró nada: para borrar, corré purgar -confirmar")
	} else {
		a.decir("negocios borrados: %d", borrados)
	}
	return errors.Join(errores...)
}

// anotarCuentas dice qué cuentas hay que borrar a mano en Auth0. El código de una
// cuenta es un dato de la persona: con Cuentas, no pasa por la salida.
func (a *Admin) anotarCuentas(subs []string) error {
	if len(subs) > 0 && a.Cuentas != nil {
		a.decir("  cuentas para borrar en Auth0: %d", len(subs))
	}
	for _, sub := range subs {
		if a.Cuentas == nil {
			a.decir("  cuenta para borrar en Auth0: %s", sub)
		} else if _, err := fmt.Fprintln(a.Cuentas, sub); err != nil {
			return fmt.Errorf("anotar una cuenta de Auth0: %w", err)
		}
	}
	return nil
}

// hayQueBorrar dice si el negocio ya cumplió su plazo, y por qué. Sin motivo, no
// hay nada que contar de él.
func hayQueBorrar(n sqlcgen.Negocio, ahora time.Time) (borrar bool, motivo string) {
	s := suscripcion(n)
	cumple, hay := s.SeBorraEn(ahora)
	if !hay || ahora.Before(cumple) {
		return false, ""
	}
	if s.Estado(ahora) == planes.BajaPedida {
		return true, "pidió la baja el " + n.BajaSolicitadaEn.Format(time.DateOnly)
	}
	vencido := "venció el " + s.Vence().Format(time.DateOnly)
	// El aviso le pidió que eligiera un plan para no perder los datos, y lo hizo.
	// Lo que falta es nuestro: registrar el pago.
	if n.PlanElegido != nil {
		return false, vencido + " pero eligió un plan el " + n.PlanElegidoEn.Format(time.DateOnly) + " y falta activarlo: mirá pendientes"
	}
	cuando, avisado := seBorraEn(n, ahora)
	switch {
	case !avisado:
		return false, vencido + " pero todavía no se le avisó: corré avisar"
	case ahora.Before(cuando):
		return false, vencido + " pero se le avisó hace poco: se borra desde el " + cuando.Format(time.DateOnly)
	}
	return true, vencido + " y se le avisó el " + n.AvisoBorradoEn.Format(time.DateOnly)
}

// borrar elimina un negocio y a las personas que solo estaban ahí. Devuelve con qué
// cuentas de Auth0 entraban.
func (a *Admin) borrar(ctx context.Context, id uuid.UUID) (borrado bool, subs []string, err error) {
	err = pgx.BeginFunc(ctx, a.BD, func(tx pgx.Tx) error {
		// Con la fila bloqueada se vuelve a mirar: el dueño puede haber cancelado la
		// baja desde que se armó la lista.
		n, err := bloquear(ctx, tx, id)
		if errors.Is(err, errNoExiste) {
			return nil // lo borró otra purga
		}
		if err != nil {
			return err
		}
		if borrado, _ = hayQueBorrar(n, a.Ahora); !borrado {
			return nil
		}

		q := sqlcgen.New(tx)
		personas, err := q.PersonasDelNegocio(ctx, id)
		if err != nil {
			return fmt.Errorf("listar a las personas: %w", err)
		}
		if err := q.BorrarNegocio(ctx, id); err != nil {
			return fmt.Errorf("borrar el negocio: %w", err)
		}
		for _, persona := range personas {
			sub, err := borrarSiQuedoSola(ctx, tx, persona)
			if err != nil {
				return err
			}
			if sub != "" {
				subs = append(subs, sub)
			}
		}
		return nil
	})
	if err != nil {
		return false, nil, err
	}
	return borrado, subs, nil
}

// borrarSiQuedoSola borra a una persona si ningún otro negocio la nombra, ni como
// miembro ni en algo que haya registrado. Eso lo decide la base: todas esas
// columnas son claves foráneas hacia usuarios, y no la deja borrar si alguna la
// usa. Así no hay una lista de tablas para mantener acá.
func borrarSiQuedoSola(ctx context.Context, tx pgx.Tx, id uuid.UUID) (sub string, err error) {
	// La transacción de adentro es un SAVEPOINT: si la base se niega, se deshace
	// solo este intento.
	err = pgx.BeginFunc(ctx, tx, func(intento pgx.Tx) error {
		sub, err = sqlcgen.New(intento).BorrarUsuario(ctx, id)
		return err
	})
	if db.NoExiste(err) { // el error de clave foránea
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("borrar a la persona: %w", err)
	}
	return sub, nil
}
