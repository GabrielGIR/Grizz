// Package db abre la base y corre cada operación dentro de una transacción con
// el contexto que necesita RLS (ADR-0004, ADR-0014).
//
// No hay otra forma de llegar a los datos: el pool no se exporta, así que una
// consulta no puede olvidarse del contexto.
package db

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// valorRepetido es el código de Postgres para una restricción UNIQUE.
const valorRepetido = "23505"

var (
	// ErrSinAcceso: la persona no trabaja en ese negocio, o el negocio no
	// existe. Responden igual a propósito, para no revelar cuáles existen.
	ErrSinAcceso = problema.Nuevo(http.StatusForbidden, "sin_acceso", "no tenés acceso a este negocio")

	// ErrEmailEnUso: ese email ya entró con otro método, por ejemplo Google.
	ErrEmailEnUso = problema.Nuevo(http.StatusConflict, "email_en_uso",
		"ya tenés cuenta: entrá con el método que usaste la primera vez")
)

// DB es la conexión de la API, con el rol app_api.
type DB struct{ pool *pgxpool.Pool }

// Usuario es la persona que hace el request.
type Usuario struct {
	ID     uuid.UUID
	Email  string
	Nombre string
}

// Membresia es lo que la persona puede hacer en el negocio del request.
type Membresia struct {
	NegocioID  uuid.UUID
	UsuarioID  uuid.UUID
	Rol        string
	SucursalID *uuid.UUID // nil para el dueño, que trabaja en todas
}

// Abrir prepara el pool. No se conecta todavía: la primera consulta lo hace.
func Abrir(url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("leer la URL de la base: %w", err)
	}
	// Una Lambda atiende un request por vez (ADR-0028, M-3).
	cfg.MaxConns = 2
	cfg.MaxConnIdleTime = time.Minute
	// Mientras la Lambda está congelada, Neon puede cortar las conexiones. Se
	// prueban siempre antes de usarlas, y una muerta se cambia por otra. Por
	// defecto pgx solo prueba las que llevan más de un segundo libres.
	cfg.ShouldPing = func(context.Context, pgxpool.ShouldPingParams) bool { return true }

	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("preparar el pool: %w", err)
	}
	return &DB{pool: pool}, nil
}

// Cerrar espera a que se devuelvan las conexiones y las cierra.
func (d *DB) Cerrar() { d.pool.Close() }

// EnUsuario corre fn en una transacción que sabe quién pregunta, pero no en qué
// negocio. Es para lo que se hace antes de elegir uno. La primera vez que
// alguien entra, le crea el usuario.
//
// Si fn devuelve un error, no se guarda nada.
func (d *DB) EnUsuario(ctx context.Context, i auth.Identidad, fn func(tx pgx.Tx, u Usuario) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if err := fijar(ctx, q, "app.auth0_sub", i.Sub); err != nil {
			return err
		}
		u, err := buscarOCrear(ctx, q, i)
		if err != nil {
			return err
		}
		if err := fijar(ctx, q, "app.usuario_id", u.ID.String()); err != nil {
			return err
		}
		peticion.Anotar(ctx, "usuario_id", u.ID.String())
		return fn(tx, u)
	})
}

// EnNegocio corre fn en una transacción donde RLS solo deja ver y tocar los
// datos de negocioID. Si la persona no trabaja ahí, devuelve ErrSinAcceso y fn
// no corre.
//
// Si fn devuelve un error, no se guarda nada.
func (d *DB) EnNegocio(ctx context.Context, i auth.Identidad, negocioID uuid.UUID, fn func(tx pgx.Tx, m Membresia) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)

		// 1. Quién pregunta. Con el sub, RLS deja ver solo su fila de usuarios.
		if err := fijar(ctx, q, "app.auth0_sub", i.Sub); err != nil {
			return err
		}
		u, err := q.UsuarioPorSub(ctx, i.Sub)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSinAcceso
		}
		if err != nil {
			return fmt.Errorf("buscar al usuario: %w", err)
		}
		if err := fijar(ctx, q, "app.usuario_id", u.ID.String()); err != nil {
			return err
		}
		peticion.Anotar(ctx, "usuario_id", u.ID.String())

		// 2. Si trabaja en ese negocio. Va antes de fijar el negocio: recién
		// cuando se sabe que sí, RLS le muestra los datos.
		m, err := q.MembresiaActiva(ctx, sqlcgen.MembresiaActivaParams{NegocioID: negocioID, UsuarioID: u.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSinAcceso
		}
		if err != nil {
			return fmt.Errorf("buscar la membresía: %w", err)
		}

		// 3. En qué negocio. Desde acá, RLS filtra todo por este.
		if err := fijar(ctx, q, "app.negocio_id", negocioID.String()); err != nil {
			return err
		}
		peticion.Anotar(ctx, "negocio_id", negocioID.String())
		return fn(tx, Membresia{NegocioID: negocioID, UsuarioID: u.ID, Rol: m.Rol, SucursalID: m.SucursalID})
	})
}

// ElegirNegocio fija el negocio de una transacción de EnUsuario, sin comprobar
// que la persona trabaje ahí. Es solo para los dos casos donde todavía no puede
// trabajar: crear el negocio y aceptar una invitación. Para todo lo demás está
// EnNegocio.
func ElegirNegocio(ctx context.Context, tx pgx.Tx, negocioID uuid.UUID) error {
	peticion.Anotar(ctx, "negocio_id", negocioID.String())
	return fijar(ctx, sqlcgen.New(tx), "app.negocio_id", negocioID.String())
}

func fijar(ctx context.Context, q *sqlcgen.Queries, variable, valor string) error {
	if err := q.FijarContexto(ctx, sqlcgen.FijarContextoParams{Variable: variable, Valor: valor}); err != nil {
		return fmt.Errorf("fijar %s: %w", variable, err)
	}
	return nil
}

// buscarOCrear devuelve al usuario del token. Lo crea si es la primera vez que
// entra y actualiza el email o el nombre si cambiaron en Auth0.
func buscarOCrear(ctx context.Context, q *sqlcgen.Queries, i auth.Identidad) (Usuario, error) {
	u, err := q.UsuarioPorSub(ctx, i.Sub)
	if errors.Is(err, pgx.ErrNoRows) {
		return crear(ctx, q, i)
	}
	if err != nil {
		return Usuario{}, fmt.Errorf("buscar al usuario: %w", err)
	}
	if i.Nombre == i.Email { // el token vino sin nombre: no pisa el que ya se conocía
		i.Nombre = u.Nombre
	}
	if u.Email == i.Email && u.Nombre == i.Nombre {
		return Usuario(u), nil // el caso de casi todos los requests: no escribe
	}

	err = q.ActualizarUsuario(ctx, sqlcgen.ActualizarUsuarioParams{Auth0Sub: i.Sub, Email: i.Email, Nombre: i.Nombre})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == valorRepetido {
		return Usuario{}, ErrEmailEnUso
	}
	if err != nil {
		return Usuario{}, fmt.Errorf("actualizar al usuario: %w", err)
	}
	return Usuario{ID: u.ID, Email: i.Email, Nombre: i.Nombre}, nil
}

func crear(ctx context.Context, q *sqlcgen.Queries, i auth.Identidad) (Usuario, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Usuario{}, fmt.Errorf("generar el ID: %w", err)
	}
	creados, err := q.CrearUsuario(ctx, sqlcgen.CrearUsuarioParams{
		ID: id, Auth0Sub: i.Sub, Email: i.Email, Nombre: i.Nombre,
	})
	if err != nil {
		return Usuario{}, fmt.Errorf("crear al usuario: %w", err)
	}
	if creados == 1 {
		return Usuario{ID: id, Email: i.Email, Nombre: i.Nombre}, nil
	}

	// Chocó con una fila que ya estaba. Si es de la misma persona, la creó otro
	// request suyo mientras tanto. Si no, el email es de otra cuenta.
	u, err := q.UsuarioPorSub(ctx, i.Sub)
	if errors.Is(err, pgx.ErrNoRows) {
		return Usuario{}, ErrEmailEnUso
	}
	if err != nil {
		return Usuario{}, fmt.Errorf("buscar al usuario: %w", err)
	}
	return Usuario(u), nil
}
