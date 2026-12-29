// Command api levanta el servidor HTTP de Grizz.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/servidor"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := correr(); err != nil {
		slog.Error("el servidor se detuvo", "error", err)
		os.Exit(1)
	}
}

func correr() error {
	srv := &http.Server{
		Addr:              "localhost:" + cmp.Or(os.Getenv("PUERTO"), "8080"), // solo esta máquina, no la red
		Handler:           servidor.Nuevo(),
		ReadHeaderTimeout: 5 * time.Second, // ADR-0017
	}

	ctx, soltar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer soltar()

	fallo := make(chan error, 1)
	go func() { fallo <- srv.ListenAndServe() }()
	slog.Info("levantando la API", "direccion", srv.Addr)

	select {
	case err := <-fallo:
		return err
	case <-ctx.Done():
	}
	soltar() // un segundo Ctrl+C corta sin esperar

	slog.Info("apagando: se terminan los pedidos en curso")
	limite, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	if err := srv.Shutdown(limite); err != nil {
		return errors.Join(errors.New("quedaron pedidos sin terminar"), err)
	}
	return nil
}
