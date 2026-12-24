// Package dbtest levanta un Postgres real para los tests, con los mismos roles
// y migraciones que el de verdad.
//
// Lo levanta con Docker. Donde no hay, GRIZZ_PRUEBAS_PG es la conexión de
// superusuario a la base grizz de un Postgres 17 ya preparado con
// infra/local/01-preparar.sh: cada paquete trabaja en una copia propia.
package dbtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

	if url := os.Getenv("GRIZZ_PRUEBAS_PG"); url != "" {
		return copiar(ctx, url)
	}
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

	return abrir(ctx, direccion+"/grizz")
})

// copiar crea una base igual a la de esa conexión y devuelve la copia. Hay que
// estar parado en otra: Postgres no copia una base en uso.
func copiar(ctx context.Context, url string) (*Base, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	original := cfg.Database
	cfg.Database = "postgres"
	con, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer func() { _ = con.Close(ctx) }()
	copia := fmt.Sprintf("%s_%d", original, os.Getpid())
	// CREATE DATABASE no acepta parámetros.
	_, err = con.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{copia}.Sanitize()+" TEMPLATE "+pgx.Identifier{original}.Sanitize()+" OWNER app_migraciones")
	if err != nil {
		return nil, err
	}
	return abrir(ctx, fmt.Sprintf("%s:%d/%s", cfg.Host, cfg.Port, copia))
}

// abrir aplica las migraciones y se conecta con los dos roles.
func abrir(ctx context.Context, direccion string) (*Base, error) {
	urlAdmin := "postgres://app_migraciones:local@" + direccion
	if _, err := migraciones.Aplicar(ctx, urlAdmin); err != nil {
		return nil, err
	}
	b := &Base{URL: "postgres://app_api:local@" + direccion}
	var err error
	if b.Admin, err = pgxpool.New(ctx, urlAdmin); err != nil {
		return nil, err
	}
	if b.API, err = pgxpool.New(ctx, b.URL); err != nil {
		return nil, err
	}
	return b, nil
}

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
