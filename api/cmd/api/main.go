// Comando api: levanta el servidor HTTP de Grizz.
//
// main solo conecta las piezas; la lógica vive en internal/.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/servidor"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := correr(); err != nil {
		slog.Error("la API terminó con error", "error", err)
		os.Exit(1)
	}
}

func correr() error {
	cfg, err := config.Leer(os.Getenv)
	if err != nil {
		return err
	}

	// ctx se cancela con Ctrl+C o cuando el sistema pide terminar el proceso.
	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()

	return servidor.Correr(ctx, servidor.Nuevo(cfg.Puerto))
}
