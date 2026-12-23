package db

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Repetido dice si err es por un valor que tenía que ser único, y qué
// restricción o índice lo impidió.
func Repetido(err error) (restriccion string, ok bool) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == valorRepetido {
		return pg.ConstraintName, true
	}
	return "", false
}

// claveForanea es el código de Postgres para una referencia a algo que no existe.
const claveForanea = "23503"

// NoExiste dice si err es por apuntar a una fila que no existe, o que es de otro
// negocio: las claves foráneas llevan negocio_id, así que da lo mismo.
func NoExiste(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == claveForanea
}
