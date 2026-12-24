// Package peticion guarda en el contexto los datos de cada request que después
// salen en el log y en los errores.
package peticion

import (
	"context"
	"log/slog"
	"slices"
)

// Las claves del contexto son tipos propios y no strings, para que no choquen
// con las de otro paquete.
type (
	claveID    struct{}
	claveDatos struct{}
)

// ConID devuelve un contexto que lleva el ID del request.
func ConID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, claveID{}, id)
}

// ID devuelve el ID del request, o "" si nadie lo puso.
func ID(ctx context.Context) string {
	id, _ := ctx.Value(claveID{}).(string)
	return id
}

// Datos junta lo que se va sabiendo de un request mientras se atiende.
type Datos struct{ campos []any }

// ConDatos devuelve un contexto donde se puede anotar, y dónde quedan los datos.
//
// Es un puntero porque el log se escribe afuera, después de que los handlers
// de adentro anotaron: un valor puesto en el contexto de ellos no se vería.
func ConDatos(ctx context.Context) (context.Context, *Datos) {
	d := &Datos{}
	return context.WithValue(ctx, claveDatos{}, d), d
}

// Anotar agrega un dato a la línea de log del request, una sola vez: un request
// puede abrir más de una transacción. Sin ConDatos no hace nada.
func Anotar(ctx context.Context, clave, valor string) {
	d, ok := ctx.Value(claveDatos{}).(*Datos)
	if !ok {
		return
	}
	dato := slog.String(clave, valor)
	repetido := slices.ContainsFunc(d.campos, func(c any) bool {
		a, esAtributo := c.(slog.Attr)
		return esAtributo && a.Equal(dato)
	})
	if !repetido {
		d.campos = append(d.campos, dato)
	}
}

// Campos devuelve lo anotado, listo para pasárselo a slog.
func (d *Datos) Campos() []any { return d.campos }
