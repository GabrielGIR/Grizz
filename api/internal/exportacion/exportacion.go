// Package exportacion arma el .zip con todos los datos de un negocio.
//
// Está afuera de nucleo y de modulos porque lee las tablas de los dos.
package exportacion

import (
	"bytes"
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// maxZip es lo más grande que se puede descargar. Lambda corta las respuestas a
// los 6 MB, y un archivo binario viaja en base64, que ocupa un tercio más: 4,5 MB
// se convierten en 6 millones de bytes y queda lugar para las cabeceras.
const maxZip = 4_500_000

var errMuyGrande = problema.Nuevo(http.StatusRequestEntityTooLarge, "exportacion_muy_grande",
	"tu negocio tiene demasiados datos para bajarlos desde acá: escribinos a soporte y te mandamos el archivo")

// Manejador atiende la descarga.
type Manejador struct{ Acceso *acceso.Guardia }

// ExportarDatos atiende GET /v1/exportacion. Usa Leer a propósito: el dueño se
// puede llevar sus datos siempre, también con la cuenta vencida (RN-31).
func (m *Manejador) ExportarDatos(ctx context.Context, pedido contrato.ExportarDatosRequestObject) (contrato.ExportarDatosResponseObject, error) {
	// El zip se junta en memoria, ya comprimido, y se responde recién cuando está
	// completo: así un error en el medio llega como error y no como un archivo
	// cortado.
	var zip conTope
	err := m.Acceso.Leer(ctx, pedido.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		return escribirZip(ctx, tx, &zip, a)
	})
	if err != nil {
		return nil, err
	}
	return contrato.ExportarDatos200ApplicationzipResponse{Body: &zip.datos, ContentLength: int64(zip.datos.Len())}, nil
}

// conTope guarda lo que le escriben, hasta maxZip. Al pasarse da error, y ahí
// termina la exportación: no sigue leyendo para nada.
type conTope struct{ datos bytes.Buffer }

func (c *conTope) Write(p []byte) (int, error) {
	if c.datos.Len()+len(p) > maxZip {
		return 0, errMuyGrande
	}
	return c.datos.Write(p)
}
