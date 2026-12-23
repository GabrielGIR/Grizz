// Package servidor arma el servidor HTTP: rutas, timeouts y apagado ordenado.
package servidor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/web"
)

// esperaApagado es cuánto se espera a los requests en curso antes de cortar.
const esperaApagado = 10 * time.Second

// Nuevo arma el servidor, sin arrancarlo. v1 atiende todo lo que empieza con
// /v1/; el resto va a rutas().
//
// local es la entrada sin Auth0 para desarrollar. En AWS es nil y /local/ no
// existe.
func Nuevo(puerto int, v1, local http.Handler) *http.Server {
	raiz := http.NewServeMux()
	raiz.Handle("/", rutas())
	raiz.Handle("/v1/", v1)
	if local != nil {
		raiz.Handle("/local/", local)
	}

	return &http.Server{
		Addr: fmt.Sprintf(":%d", puerto),
		// El orden importa: el ID va primero para que lo tengan todos, y
		// Registrar envuelve a Recuperar para anotar también los 500.
		Handler: web.Encadenar(raiz, web.IDPeticion, web.Registrar, web.Recuperar, web.LimitarCuerpo),
		// Sin estos límites, un cliente lento ocupa una conexión para siempre.
		ReadHeaderTimeout: 5 * time.Second, // ADR-0017
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second, // más que los 25 s de la Lambda
		IdleTimeout:       60 * time.Second,
	}
}

// Correr atiende requests hasta que se cancela ctx. Al cancelarse deja de
// aceptar requests nuevos y espera a que terminen los que están en curso.
func Correr(ctx context.Context, srv *http.Server) error {
	// Abrir el puerto acá hace que "puerto ocupado" se informe enseguida.
	l, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("abrir el puerto: %w", err)
	}
	return atender(ctx, srv, l)
}

func atender(ctx context.Context, srv *http.Server, l net.Listener) error {
	slog.Info("API escuchando", "direccion", l.Addr().String())

	// Serve bloquea, así que corre en otra goroutine y avisa por el canal.
	termino := make(chan error, 1)
	go func() { termino <- srv.Serve(l) }()

	select {
	case err := <-termino:
		return fmt.Errorf("atender requests: %w", err)
	case <-ctx.Done():
	}

	slog.Info("apagando la API")
	// ctx ya está cancelado: el plazo del apagado necesita uno nuevo.
	ctxApagado, cancelar := context.WithTimeout(context.Background(), esperaApagado)
	defer cancelar()
	if err := srv.Shutdown(ctxApagado); err != nil {
		return fmt.Errorf("apagar el servidor: %w", err)
	}
	if err := <-termino; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("atender requests: %w", err)
	}
	return nil
}
