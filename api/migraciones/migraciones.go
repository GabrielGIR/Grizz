// Package migraciones tiene el esquema de la base, en archivos SQL numerados, y
// sabe aplicarlos.
package migraciones

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // registra el driver "pgx" para database/sql
	"github.com/pressly/goose/v3"
)

// Los .sql quedan dentro del binario: no hay archivos para copiar al servidor.
//
//go:embed *.sql
var archivos embed.FS

// Aplicar corre las migraciones que faltan y devuelve cuáles corrió. url tiene
// que ser la de app_migraciones: es el dueño de las tablas.
func Aplicar(ctx context.Context, url string) ([]string, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("abrir la base: %w", err)
	}
	defer func() { _ = db.Close() }()

	goose, err := goose.NewProvider(goose.DialectPostgres, db, archivos)
	if err != nil {
		return nil, fmt.Errorf("leer las migraciones: %w", err)
	}
	resultados, err := goose.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("aplicar las migraciones: %w", err)
	}

	var corridas []string
	for _, r := range resultados {
		corridas = append(corridas, r.Source.Path)
	}
	return corridas, nil
}
