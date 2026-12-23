// Package pagina arma los listados de a partes. El cliente pide la página
// siguiente devolviendo el cursor que recibió, sin saber qué tiene adentro.
//
// Se pagina por cursor y no por número de página: si entra una venta nueva
// mientras alguien recorre la lista, no se repite ni se saltea ninguna.
package pagina

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// Cursor es la última fila de una página: por qué se ordena y, para desempatar,
// su ID. Vacío, es el principio de la lista.
type Cursor struct {
	Clave string    `json:"c"`
	ID    uuid.UUID `json:"i"`
}

var errCursor = problema.Nuevo(http.StatusBadRequest, "cursor_invalido", "ese cursor no es de esta lista")

// Leer interpreta el cursor que mandó el cliente. Sin cursor devuelve nil.
func Leer(texto *string) (*Cursor, error) {
	if texto == nil || *texto == "" {
		return nil, nil
	}
	crudo, err := base64.RawURLEncoding.DecodeString(*texto)
	if err != nil {
		return nil, errCursor
	}
	var c Cursor
	if err := json.Unmarshal(crudo, &c); err != nil {
		return nil, errCursor
	}
	return &c, nil
}

// PorFecha arma el cursor de una lista ordenada por fecha.
func PorFecha(t time.Time, id uuid.UUID) Cursor {
	return Cursor{Clave: t.UTC().Format(time.RFC3339Nano), ID: id}
}

// LeerPorFecha interpreta un cursor de PorFecha. Sin cursor devuelve nil, nil.
func LeerPorFecha(texto *string) (*time.Time, *uuid.UUID, error) {
	c, err := Leer(texto)
	if err != nil || c == nil {
		return nil, nil, err
	}
	t, err := time.Parse(time.RFC3339Nano, c.Clave)
	if err != nil {
		return nil, nil, errCursor
	}
	return &t, &c.ID, nil
}

// Cortar recibe lo que devolvió una consulta con LIMIT limite+1. La fila de más
// solo sirve para saber si hay otra página: se saca, y se devuelve el cursor.
func Cortar[T any](filas []T, limite int, cursor func(T) Cursor) ([]T, *string) {
	if len(filas) <= limite {
		return filas, nil
	}
	filas = filas[:limite]
	crudo, err := json.Marshal(cursor(filas[limite-1]))
	if err != nil {
		panic(err) // un Cursor siempre se puede pasar a JSON
	}
	texto := base64.RawURLEncoding.EncodeToString(crudo)
	return filas, &texto
}

// Limite devuelve el que pidió el cliente o el de siempre. El contrato ya
// controló que esté entre 1 y 200.
func Limite(pedido *int) int {
	if pedido == nil {
		return 50
	}
	return *pedido
}
