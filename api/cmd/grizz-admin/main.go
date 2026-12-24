// Comando grizz-admin: tareas del administrador. Se conecta como
// app_migraciones, que saltea RLS, así que nunca se expone por la API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
	"github.com/GabrielGIR/Grizz/api/migraciones"
)

const uso = `Uso: grizz-admin <tarea>

  migrar
      aplica a la base las migraciones que faltan
  pendientes
      lista los planes que los dueños eligieron y falta cobrar y activar
  estado <negocio_id>
      muestra el plan, los plazos y el uso de un negocio
  activar-plan <negocio_id> <basico|pro|avanzado> <vence AAAA-MM-DD> [-sucursales N]
      registra un pago. Vence es el último día pago, y N son las sucursales
      contratadas en total: por defecto, las que eligió el dueño
  exportar <negocio_id> <archivo.zip>
      guarda todos los datos de un negocio, sin el límite de tamaño de la app
  avisar
      manda un email a los dueños de las cuentas que están por borrarse
  purgar [-confirmar] [-cuentas archivo]
      muestra qué negocios cumplieron su plazo. Con -confirmar, los borra para
      siempre. Las cuentas que hay que borrar a mano en Auth0 van a la pantalla, o
      a ese archivo

BASE_DATOS_ADMIN_URL es la conexión de app_migraciones. Sin definir, usa la
base local de docker-compose.yml.

avisar usa SMTP_SERVIDOR (host:puerto), SMTP_USUARIO, SMTP_CLAVE y
EMAIL_REMITENTE. Sin SMTP_SERVIDOR, solo dice a quién le tocaría.`

func main() {
	if err := correr(context.Background(), os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// errUso es para un comando mal escrito: además del error, muestra la ayuda.
func errUso(motivo string) error { return fmt.Errorf("%s\n\n%s", motivo, uso) }

func correr(ctx context.Context, args []string, variable func(string) string, salida io.Writer) error {
	if len(args) == 0 {
		return errUso("falta la tarea")
	}
	tarea, args := args[0], args[1:]

	// Los argumentos se leen antes de conectarse: un error de tipeo se ve igual
	// aunque la base no esté.
	var hacer func(*administracion.Admin) error
	switch tarea {
	case "migrar":
		if len(args) != 0 {
			return errUso("migrar no lleva argumentos")
		}
		return migrar(ctx, variable, salida)
	case "pendientes":
		if len(args) != 0 {
			return errUso("pendientes no lleva argumentos")
		}
		hacer = func(a *administracion.Admin) error { return a.Pendientes(ctx) }
	case "estado":
		if len(args) != 1 {
			return errUso("estado lleva el ID del negocio")
		}
		id, err := uuid.Parse(args[0])
		if err != nil {
			return fmt.Errorf("%q no es un ID", args[0])
		}
		hacer = func(a *administracion.Admin) error { return a.Estado(ctx, id) }
	case "activar-plan":
		pago, err := leerPago(args)
		if err != nil {
			return err
		}
		hacer = func(a *administracion.Admin) error { return a.ActivarPlan(ctx, pago) }
	case "exportar":
		if len(args) != 2 {
			return errUso("exportar lleva el ID del negocio y el archivo a crear")
		}
		id, err := uuid.Parse(args[0])
		if err != nil {
			return fmt.Errorf("%q no es un ID", args[0])
		}
		hacer = func(a *administracion.Admin) error { return exportar(ctx, a, id, args[1]) }
	case "avisar":
		if len(args) != 0 {
			return errUso("avisar no lleva argumentos")
		}
		enviar, err := administracion.EnviarPorSMTP(variable)
		if err != nil {
			return err
		}
		hacer = func(a *administracion.Admin) error { return a.Avisar(ctx, enviar) }
	case "purgar":
		opciones := opcionesDe(tarea)
		confirmar := opciones.Bool("confirmar", false, "")
		cuentas := opciones.String("cuentas", "", "")
		if err := opciones.Parse(args); err != nil || opciones.NArg() != 0 {
			return errUso("purgar solo lleva -confirmar y -cuentas")
		}
		hacer = func(a *administracion.Admin) error {
			if *cuentas == "" {
				return a.Purgar(ctx, *confirmar)
			}
			f, err := os.OpenFile(*cuentas, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				return fmt.Errorf("abrir el archivo de cuentas: %w", err)
			}
			a.Cuentas = f
			return errors.Join(a.Purgar(ctx, *confirmar), f.Close())
		}
	default:
		return errUso(fmt.Sprintf("no existe la tarea %q", tarea))
	}

	bd, err := pgxpool.New(ctx, config.URLAdmin(variable))
	if err != nil {
		return fmt.Errorf("abrir la base: %w", err)
	}
	defer bd.Close()
	return hacer(&administracion.Admin{BD: bd, Salida: salida, Ahora: time.Now()})
}

// exportar no pisa un archivo que ya esté, y si algo falla no deja uno a medias.
func exportar(ctx context.Context, a *administracion.Admin, id uuid.UUID, archivo string) error {
	f, err := os.OpenFile(archivo, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("crear el archivo: %w", err)
	}
	if err := errors.Join(a.Exportar(ctx, id, f), f.Close()); err != nil {
		return errors.Join(err, os.Remove(archivo))
	}
	return nil
}

func migrar(ctx context.Context, variable func(string) string, salida io.Writer) error {
	corridas, err := migraciones.Aplicar(ctx, config.URLAdmin(variable))
	if err != nil {
		return err
	}
	for _, m := range corridas {
		_, _ = fmt.Fprintln(salida, "aplicada", m)
	}
	if len(corridas) == 0 {
		_, _ = fmt.Fprintln(salida, "la base ya estaba al día")
	}
	return nil
}

func leerPago(args []string) (administracion.Pago, error) {
	if len(args) < 3 {
		return administracion.Pago{}, errUso("activar-plan lleva el ID del negocio, el plan y el vencimiento")
	}
	id, err := uuid.Parse(args[0])
	if err != nil {
		return administracion.Pago{}, fmt.Errorf("%q no es un ID", args[0])
	}
	p := administracion.Pago{NegocioID: id, Plan: planes.Plan(args[1]), Vence: args[2]}

	opciones := opcionesDe("activar-plan")
	opciones.Func("sucursales", "", func(texto string) error {
		n, err := strconv.ParseInt(texto, 10, 32)
		if err != nil || n < 1 {
			return errors.New("tiene que ser un número, de 1 en adelante")
		}
		p.Sucursales = int32(n)
		return nil
	})
	// flag deja de leer en el primer argumento que no es una opción, por eso
	// -sucursales va al final.
	if err := opciones.Parse(args[3:]); err != nil {
		return administracion.Pago{}, errUso(err.Error())
	}
	if opciones.NArg() != 0 {
		return administracion.Pago{}, errUso(fmt.Sprintf("sobra %q", opciones.Args()))
	}
	return p, nil
}

// opcionesDe prepara las opciones de una tarea sin que flag escriba por su cuenta:
// la ayuda es una sola.
func opcionesDe(tarea string) *flag.FlagSet {
	opciones := flag.NewFlagSet(tarea, flag.ContinueOnError)
	opciones.SetOutput(io.Discard)
	return opciones
}
