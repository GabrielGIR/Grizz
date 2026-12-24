// Package ids revisa los IDs que genera el cliente (ADR-0026).
package ids

import (
	"encoding/binary"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// tolerancia es cuánto puede diferir el reloj del dispositivo del nuestro.
const tolerancia = 10 * time.Minute

var (
	errVersion = problema.Nuevo(http.StatusUnprocessableEntity, "id_invalido", "el ID tiene que ser un UUID versión 7")
	errReloj   = problema.Nuevo(http.StatusUnprocessableEntity, "reloj_corrido", "la hora de tu dispositivo está corrida: corregila y probá de nuevo")
)

// Nuevo es el ID de algo que se está creando: el que propuso el cliente, si vale,
// o uno generado acá.
func Nuevo(pedido *uuid.UUID, ahora time.Time) (uuid.UUID, error) {
	if pedido != nil {
		return *pedido, Validar(*pedido, ahora)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return id, fmt.Errorf("generar el ID: %w", err)
	}
	return id, nil
}

// Validar rechaza los IDs que no son UUID v7 o que traen una hora a más de 10
// minutos de ahora. Un UUID v7 empieza con la hora de quien lo generó, y un
// celular con el reloj mal desordenaría la base.
func Validar(id uuid.UUID, ahora time.Time) error {
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		return errVersion
	}
	// Los primeros 48 bits son los milisegundos desde 1970.
	ms := binary.BigEndian.Uint64(id[:8]) >> 16
	if ahora.Sub(time.UnixMilli(int64(ms))).Abs() > tolerancia {
		return errReloj
	}
	return nil
}
