// Package dbtest levanta un Postgres real para los tests, con los mismos roles
// y migraciones que el de verdad. Necesita Docker.
package dbtest

import (
	"context"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/migraciones"
)

// Base es un Postgres con el esquema ya aplicado.
type Base struct {
	// API se conecta como app_api: RLS y los permisos la limitan, igual que en
	// producción. Es la que hay que usar para probar que algo NO se puede.
	API *pgxpool.Pool
	// Admin se conecta como app_migraciones, que saltea RLS. Es para preparar
	// datos y para mirar qué quedó guardado.
	Admin *pgxpool.Pool
	// URL es la conexión de app_api, para db.Abrir.
	URL string
}

var levantar = sync.OnceValues(func() (*Base, error) {
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelar()

	contenedor, err := testcontainers.Run(ctx, "postgres:17-alpine",
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": "local"}),
		testcontainers.WithExposedPorts("5432/tcp"),
		testcontainers.WithFiles(
			// Los mismos archivos que usa docker-compose.yml.
			testcontainers.ContainerFile{
				HostFilePath: raiz("infra/local/01-preparar.sh"), FileMode: 0o755,
				ContainerFilePath: "/docker-entrypoint-initdb.d/01-preparar.sh",
			},
			testcontainers.ContainerFile{
				HostFilePath: raiz("infra/sql/roles.sql"), FileMode: 0o644,
				ContainerFilePath: "/infra/sql/roles.sql",
			},
		),
		testcontainers.WithWaitStrategy(wait.ForAll(
			// Postgres arranca dos veces: una para inicializarse y la definitiva.
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		)),
	)
	if err != nil {
		return nil, err
	}
	direccion, err := contenedor.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		return nil, err
	}

	urlAdmin := "postgres://app_migraciones:local@" + direccion + "/grizz"
	if _, err := migraciones.Aplicar(ctx, urlAdmin); err != nil {
		return nil, err
	}
	b := &Base{URL: "postgres://app_api:local@" + direccion + "/grizz"}
	if b.Admin, err = pgxpool.New(ctx, urlAdmin); err != nil {
		return nil, err
	}
	if b.API, err = pgxpool.New(ctx, b.URL); err != nil {
		return nil, err
	}
	return b, nil
})

// Nueva devuelve la base de los tests. Todos los de un paquete comparten la
// misma, así que cada uno crea sus propios negocios. El contenedor se borra
// solo cuando termina el proceso.
func Nueva(t *testing.T) *Base {
	t.Helper()
	b, err := levantar()
	if err != nil {
		t.Fatalf("no se pudo levantar Postgres (¿está abierto Docker?): %v", err)
	}
	return b
}

// Negocio es un negocio de prueba con su dueño.
type Negocio struct {
	ID      uuid.UUID
	DuenoID uuid.UUID
	Dueno   auth.Identidad
}

// CrearNegocio crea un negocio nuevo, distinto en cada llamada, con un dueño.
func (b *Base) CrearNegocio(t *testing.T) Negocio {
	t.Helper()
	n := Negocio{ID: NuevoID(t)}
	n.DuenoID, n.Dueno = b.CrearUsuario(t)
	b.Ejecutar(t, `INSERT INTO negocios (id, nombre, condicion_iva, prueba_hasta, creado_por)
		VALUES ($1, 'Negocio de prueba', 'monotributo', now() + interval '30 days', $2)`, n.ID, n.DuenoID)
	b.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, creado_por)
		VALUES ($1, $2, $3, 'dueno', $3)`, NuevoID(t), n.ID, n.DuenoID)
	return n
}

// CrearUsuario crea a una persona que todavía no trabaja en ningún negocio.
func (b *Base) CrearUsuario(t *testing.T) (uuid.UUID, auth.Identidad) {
	t.Helper()
	id := NuevoID(t)
	i := auth.Identidad{Sub: "test|" + id.String(), Email: id.String() + "@ejemplo.com", Nombre: "Persona de prueba"}
	b.Ejecutar(t, `INSERT INTO usuarios (id, auth0_sub, email, nombre) VALUES ($1, $2, $3, $4)`,
		id, i.Sub, i.Email, i.Nombre)
	return id, i
}

// Ejecutar corre una sentencia como app_migraciones y falla el test si da error.
func (b *Base) Ejecutar(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := b.Admin.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("preparar datos: %v", err)
	}
}

// NuevoID genera un UUID v7.
func NuevoID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// raiz arma una ruta desde la raíz del repo, sin importar dónde corra el test.
func raiz(ruta string) string {
	_, este, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(este), "../../../..", ruta)
}
