package web

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
)

const (
	// maxCuerpo es el tamaño máximo del cuerpo de un request (ADR-0015).
	maxCuerpo = 1 << 20 // 1 MB

	// La importación lleva un archivo de hasta 2 MB dentro del JSON, donde los
	// saltos de línea y las comillas ocupan el doble.
	rutaImportar      = "/v1/importaciones"
	maxCuerpoImportar = 4 << 20
)

// Middleware envuelve un handler para hacer algo antes o después de él.
type Middleware = func(http.Handler) http.Handler

// Encadenar envuelve h con los middlewares. El primero es el de más afuera: es
// el primero que ve el request y el último que ve la respuesta.
func Encadenar(h http.Handler, middlewares ...Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}

// Registrar escribe una línea de log por request (ADR-0017). Nunca registra el
// cuerpo, el token ni la URL completa.
func Registrar(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		ctx, datos := peticion.ConDatos(r.Context())
		respuesta := &respuestaObservada{ResponseWriter: w, estado: http.StatusOK}

		siguiente.ServeHTTP(respuesta, r.WithContext(ctx))

		campos := append([]any{
			"request_id", peticion.ID(ctx),
			"metodo", r.Method,
			"estado", respuesta.estado,
			"duracion_ms", time.Since(inicio).Milliseconds(),
		}, datos.Campos()...)
		slog.InfoContext(ctx, "request", campos...)
	})
}

// Recuperar convierte un panic en un 500, para que un error de programación en
// un endpoint no corte la conexión sin respuesta.
func Recuperar(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			causa := recover()
			if causa == nil {
				return
			}
			if err, ok := causa.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(causa) // la forma acordada de cortar a propósito
			}
			err := fmt.Errorf("panic: %v\n%s", causa, debug.Stack())
			if o, ok := w.(*respuestaObservada); ok && o.empezo {
				// Ya se mandó una parte: escribir un 500 ahora la mezclaría.
				slog.ErrorContext(r.Context(), "panic con la respuesta empezada",
					"request_id", peticion.ID(r.Context()), "error", err)
				panic(http.ErrAbortHandler)
			}
			EscribirError(w, r, err)
		}()
		siguiente.ServeHTTP(w, r)
	})
}

// LimitarCuerpo corta los cuerpos demasiado grandes al leerlos.
func LimitarCuerpo(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var limite int64 = maxCuerpo
		if r.URL.Path == rutaImportar {
			limite = maxCuerpoImportar
		}
		r.Body = http.MaxBytesReader(w, r.Body, limite)
		siguiente.ServeHTTP(w, r)
	})
}

// respuestaObservada recuerda el estado con el que se respondió, que
// http.ResponseWriter no deja leer.
type respuestaObservada struct {
	http.ResponseWriter
	estado int
	empezo bool
}

func (o *respuestaObservada) WriteHeader(estado int) {
	if !o.empezo {
		o.estado, o.empezo = estado, true
	}
	o.ResponseWriter.WriteHeader(estado)
}

func (o *respuestaObservada) Write(b []byte) (int, error) {
	o.empezo = true
	return o.ResponseWriter.Write(b)
}

// Unwrap deja que http.ResponseController llegue al ResponseWriter original.
func (o *respuestaObservada) Unwrap() http.ResponseWriter { return o.ResponseWriter }
