// Comando datos-externos: trae las cotizaciones del dólar y el IPC, y los guarda.
//
// En una compu corre una vez y termina. En AWS queda escuchando y corre cada vez
// que lo invoca el programador de tareas (ADR-0018, ADR-0027).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/externos"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/secretos"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/servidor"
)

const urlLocal = "postgres://app_datos:local@localhost:5433/grizz"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := correr(); err != nil {
		slog.Error("datos externos: terminó con error", "error", err)
		os.Exit(1)
	}
}

func correr() error {
	// Lambda define esta variable siempre.
	enAWS := os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != ""
	variable, err := secretos.Agregar(context.Background(), os.Getenv, "BASE_DATOS_URL")
	if err != nil {
		return err
	}
	url := variable("BASE_DATOS_URL")
	if url == "" {
		if enAWS {
			return errors.New("en AWS es obligatoria BASE_DATOS_URL")
		}
		url = urlLocal
	}
	tarea := externos.Nueva(url)

	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()

	if !enAWS {
		return tarea.Correr(ctx)
	}
	return servidor.Correr(ctx, &http.Server{
		Addr:              ":8080", // el puerto que espera Lambda Web Adapter (ADR-0011)
		Handler:           tarea.Eventos(),
		ReadHeaderTimeout: 5 * time.Second,
	})
}
