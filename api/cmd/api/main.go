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

	"github.com/auth0/go-jwt-middleware/v3/validator"

	"github.com/GabrielGIR/Grizz/api/internal/api"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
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
	tokens, err := validadorDeTokens(cfg)
	if err != nil {
		return err
	}
	bd, err := db.Abrir(cfg.BaseDatosURL)
	if err != nil {
		return err
	}
	defer bd.Cerrar()

	v1, err := api.Nueva(bd, tokens)
	if err != nil {
		return err
	}

	// ctx se cancela con Ctrl+C o cuando el sistema pide terminar el proceso.
	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()

	return servidor.Correr(ctx, servidor.Nuevo(cfg.Puerto, v1))
}

func validadorDeTokens(cfg config.Config) (*validator.Validator, error) {
	if !cfg.TokensLocales() {
		return auth.DeAuth0(cfg.Auth0Dominio, cfg.Auth0Audiencia)
	}
	slog.Warn("modo desarrollo: se aceptan los tokens de cmd/token-local")
	clave, err := auth.ClaveLocal(config.RutaClaveLocal)
	if err != nil {
		return nil, err
	}
	return auth.Local(&clave.PublicKey)
}
