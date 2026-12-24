package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

const sinPermiso = "42501" // también es el código de una política de RLS violada

func abrir(t *testing.T, base *dbtest.Base) *db.DB {
	t.Helper()
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	return bd
}

func nada(pgx.Tx, db.Usuario) error { return nil }

func TestEnUsuarioCreaUnaSolaVez(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	quien := auth.Identidad{Sub: "test|" + uuid.NewString(), Email: uuid.NewString() + "@ejemplo.com", Nombre: "Ana"}

	// Al abrir la app, el front manda varios requests juntos.
	const juntos = 8
	ids := make([]uuid.UUID, juntos)
	var espera sync.WaitGroup
	for n := range juntos {
		espera.Go(func() {
			err := bd.EnUsuario(t.Context(), quien, func(_ pgx.Tx, u db.Usuario) error {
				ids[n] = u.ID
				return nil
			})
			if err != nil {
				t.Errorf("EnUsuario: %v", err)
			}
		})
	}
	espera.Wait()

	for _, id := range ids {
		if id != ids[0] || id == uuid.Nil {
			t.Fatalf("los requests simultáneos vieron usuarios distintos: %v", ids)
		}
	}
}

func TestEnUsuarioActualizaLosDatosDeAuth0(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	id, quien := base.CrearUsuario(t)

	quien.Nombre, quien.Email = "Nombre nuevo", "nuevo-"+quien.Email
	err := bd.EnUsuario(t.Context(), quien, func(_ pgx.Tx, u db.Usuario) error {
		if u != (db.Usuario{ID: id, Email: quien.Email, Nombre: "Nombre nuevo"}) {
			t.Errorf("usuario = %+v", u)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Un token puede venir sin nombre, y entonces auth pone el email en su lugar.
func TestUnTokenSinNombreNoPisaElQueSeConocia(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	id, quien := base.CrearUsuario(t)
	antes := quien.Nombre

	quien.Email = "nuevo-" + quien.Email
	quien.Nombre = quien.Email
	err := bd.EnUsuario(t.Context(), quien, func(_ pgx.Tx, u db.Usuario) error {
		if u != (db.Usuario{ID: id, Email: quien.Email, Nombre: antes}) {
			t.Errorf("usuario = %+v, se esperaba el nombre %q con el email nuevo", u, antes)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEnUsuarioRechazaUnEmailDeOtraCuenta(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	_, existente := base.CrearUsuario(t)

	conGoogle := auth.Identidad{Sub: "google|" + uuid.NewString(), Email: existente.Email, Nombre: "Ana"}
	if err := bd.EnUsuario(t.Context(), conGoogle, nada); !errors.Is(err, db.ErrEmailEnUso) {
		t.Errorf("error = %v, se esperaba ErrEmailEnUso", err)
	}
}

func TestEnUsuarioRechazaCambiarAUnEmailDeOtraCuenta(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	_, otra := base.CrearUsuario(t)
	_, quien := base.CrearUsuario(t)

	quien.Email = otra.Email
	if err := bd.EnUsuario(t.Context(), quien, nada); !errors.Is(err, db.ErrEmailEnUso) {
		t.Errorf("error = %v, se esperaba ErrEmailEnUso", err)
	}
}

func TestEnUsuarioDeshaceSiFallaLaFuncion(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	quien := auth.Identidad{Sub: "test|" + uuid.NewString(), Email: uuid.NewString() + "@ejemplo.com", Nombre: "Ana"}

	falla := errors.New("falla a propósito")
	if err := bd.EnUsuario(t.Context(), quien, func(pgx.Tx, db.Usuario) error { return falla }); !errors.Is(err, falla) {
		t.Fatalf("error = %v, se esperaba el de la función", err)
	}
	var cuantos int
	if err := base.Admin.QueryRow(t.Context(), `SELECT count(*) FROM usuarios WHERE auth0_sub = $1`, quien.Sub).Scan(&cuantos); err != nil {
		t.Fatal(err)
	}
	if cuantos != 0 {
		t.Error("el usuario quedó guardado aunque la función falló")
	}
}

func TestEnNegocioSoloDejaEntrarAMiembrosActivos(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	propio, ajeno := base.CrearNegocio(t), base.CrearNegocio(t)
	conBaja := base.CrearNegocio(t)
	base.Ejecutar(t, `UPDATE membresias SET baja_en = now() WHERE negocio_id = $1`, conBaja.ID)

	casos := []struct {
		nombre  string
		quien   auth.Identidad
		negocio uuid.UUID
		entra   bool
	}{
		{"el dueño", propio.Dueno, propio.ID, true},
		{"alguien de otro negocio", ajeno.Dueno, propio.ID, false},
		{"alguien dado de baja", conBaja.Dueno, conBaja.ID, false},
		{"un negocio que no existe", propio.Dueno, dbtest.NuevoID(t), false},
		{"alguien que nunca entró", auth.Identidad{Sub: "nadie"}, propio.ID, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			corrio := false
			err := bd.EnNegocio(t.Context(), c.quien, c.negocio, func(_ pgx.Tx, m db.Membresia) error {
				corrio = true
				if m.Rol != "dueno" || m.NegocioID != c.negocio || m.UsuarioID != propio.DuenoID || m.SucursalID != nil {
					t.Errorf("membresía = %+v", m)
				}
				return nil
			})
			if corrio != c.entra {
				t.Errorf("la función corrió = %v, se esperaba %v", corrio, c.entra)
			}
			if c.entra && err != nil {
				t.Errorf("dio error: %v", err)
			}
			if !c.entra && !errors.Is(err, db.ErrSinAcceso) {
				t.Errorf("error = %v, se esperaba ErrSinAcceso", err)
			}
		})
	}
}

// El aislamiento entre negocios, tabla por tabla. El de sucursales es la tarea
// del punto 4 (docs/guias/tareas/04-test-aislamiento.md).
func TestAislamientoDeNegociosYMembresias(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	a, b := base.CrearNegocio(t), base.CrearNegocio(t)

	enA := func(t *testing.T, fn func(ctx context.Context, tx pgx.Tx)) {
		t.Helper()
		// Siempre deshace: así un caso no le cambia los datos al siguiente.
		deshacer := errors.New("deshacer")
		err := bd.EnNegocio(t.Context(), a.Dueno, a.ID, func(tx pgx.Tx, _ db.Membresia) error {
			fn(t.Context(), tx)
			return deshacer
		})
		if !errors.Is(err, deshacer) {
			t.Fatal(err)
		}
	}

	t.Run("no ve filas de B", func(t *testing.T) {
		enA(t, func(ctx context.Context, tx pgx.Tx) {
			for tabla, consulta := range map[string]string{
				"negocios":   `SELECT count(*), count(*) FILTER (WHERE id = $1) FROM negocios`,
				"membresias": `SELECT count(*), count(*) FILTER (WHERE negocio_id = $1) FROM membresias`,
			} {
				var visibles, propias int
				if err := tx.QueryRow(ctx, consulta, a.ID).Scan(&visibles, &propias); err != nil {
					t.Fatal(err)
				}
				if visibles != 1 || propias != 1 {
					t.Errorf("%s: ve %d filas y %d son suyas, se esperaba 1 y 1", tabla, visibles, propias)
				}
			}
		})
	})

	t.Run("no ve a las personas de B", func(t *testing.T) {
		enA(t, func(ctx context.Context, tx pgx.Tx) {
			var visibles int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM usuarios WHERE id = $1`, b.DuenoID).Scan(&visibles); err != nil {
				t.Fatal(err)
			}
			if visibles != 0 {
				t.Error("ve al dueño de B")
			}
		})
	})

	t.Run("no puede cambiar filas de B", func(t *testing.T) {
		enA(t, func(ctx context.Context, tx pgx.Tx) {
			for _, sql := range []string{
				`UPDATE negocios SET nombre = 'robado' WHERE id = $1`,
				`UPDATE membresias SET baja_en = now() WHERE negocio_id = $1`,
			} {
				r, err := tx.Exec(ctx, sql, b.ID)
				if err != nil {
					t.Fatal(err)
				}
				if r.RowsAffected() != 0 {
					t.Errorf("%q cambió %d filas de B", sql, r.RowsAffected())
				}
			}
		})
	})

	t.Run("no puede agregar gente a B", func(t *testing.T) {
		enA(t, func(ctx context.Context, tx pgx.Tx) {
			_, err := tx.Exec(ctx, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, creado_por)
				VALUES ($1, $2, $3, 'dueno', $3)`, dbtest.NuevoID(t), b.ID, a.DuenoID)
			esperarCodigo(t, err, sinPermiso)
		})
	})
}

// Quien trabaja en dos negocios no puede usar uno para escribir en el otro.
func TestMembresiaPropiaDeOtroNegocioNoSeToca(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	a, b := base.CrearNegocio(t), base.CrearNegocio(t)
	base.Ejecutar(t, `UPDATE membresias SET usuario_id = $1 WHERE negocio_id = $2`, a.DuenoID, b.ID)

	err := bd.EnNegocio(t.Context(), a.Dueno, a.ID, func(tx pgx.Tx, _ db.Membresia) error {
		var visibles int
		if err := tx.QueryRow(t.Context(), `SELECT count(*) FROM membresias`).Scan(&visibles); err != nil {
			return err
		}
		if visibles != 2 { // por eso toda consulta filtra además por negocio_id (ADR-0023)
			t.Errorf("ve %d membresías, se esperaban las 2 propias", visibles)
		}
		r, err := tx.Exec(t.Context(), `UPDATE membresias SET baja_en = now() WHERE negocio_id = $1`, b.ID)
		if err != nil {
			return err
		}
		if r.RowsAffected() != 0 {
			t.Error("desde A dio de baja su membresía de B")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Sin contexto no se ve nada: si el código se olvida, falla cerrado.
func TestSinContextoNoSeVeNada(t *testing.T) {
	base := dbtest.Nueva(t)
	base.CrearNegocio(t)
	for _, tabla := range tablas(t, base) {
		var filas int
		if err := base.API.QueryRow(t.Context(), `SELECT count(*) FROM `+pgx.Identifier{tabla}.Sanitize()).Scan(&filas); err != nil {
			t.Fatalf("%s: %v", tabla, err)
		}
		if filas != 0 {
			t.Errorf("%s: se ven %d filas sin contexto", tabla, filas)
		}
	}
}

// La misma conexión pasa de un negocio a otro. El contexto no puede quedar
// pegado: el siguiente request heredaría los permisos del anterior.
func TestElContextoMuereConLaTransaccion(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	n := base.CrearNegocio(t)
	_, otro := base.CrearUsuario(t)

	var antes, despues int // proceso de Postgres que atendió cada transacción
	err := bd.EnNegocio(t.Context(), n.Dueno, n.ID, func(tx pgx.Tx, _ db.Membresia) error {
		return tx.QueryRow(t.Context(), `SELECT pg_backend_pid()`).Scan(&antes)
	})
	if err != nil {
		t.Fatal(err)
	}
	err = bd.EnUsuario(t.Context(), otro, func(tx pgx.Tx, _ db.Usuario) error {
		var negocio string
		err := tx.QueryRow(t.Context(), `SELECT pg_backend_pid(), coalesce(current_setting('app.negocio_id', true), '')`).
			Scan(&despues, &negocio)
		if negocio != "" {
			t.Errorf("quedó pegado el negocio %s del request anterior", negocio)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if antes != despues {
		t.Fatalf("usó otra conexión (%d y %d): así este test no prueba nada", antes, despues)
	}
}

// Mientras una Lambda está congelada, Neon corta las conexiones (ADR-0028, M-3).
func TestSeRecuperaDeConexionesCortadas(t *testing.T) {
	base := dbtest.Nueva(t)
	bd := abrir(t, base)
	_, quien := base.CrearUsuario(t)

	var proceso int
	err := bd.EnUsuario(t.Context(), quien, func(tx pgx.Tx, _ db.Usuario) error {
		return tx.QueryRow(t.Context(), `SELECT pg_backend_pid()`).Scan(&proceso)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Como app_api, porque Postgres solo deja cortar conexiones del mismo rol.
	if _, err := base.API.Exec(t.Context(), `SELECT pg_terminate_backend($1, 5000)`, proceso); err != nil {
		t.Fatal(err)
	}
	if err := bd.EnUsuario(t.Context(), quien, nada); err != nil {
		t.Errorf("con la conexión cortada dio error: %v", err)
	}
}

func esperarCodigo(t *testing.T, err error, codigo string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != codigo {
		t.Errorf("error = %v, se esperaba el código %s de Postgres", err, codigo)
	}
}
