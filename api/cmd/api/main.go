// Comando api: levanta el servidor HTTP de Grizz.
//
// main solo conecta las piezas; la lógica vive en internal/.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // las zonas horarias, adentro del binario: la imagen no las trae

	"github.com/auth0/go-jwt-middleware/v3/validator"

	"github.com/GabrielGIR/Grizz/api/internal/api"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/secretos"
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
	variable, err := secretos.Agregar(context.Background(), os.Getenv, "BASE_DATOS_URL")
	if err != nil {
		return err
	}
	cfg, err := config.Leer(variable)
	if err != nil {
		return err
	}
	tokens, entradaLocal, err := validadorDeTokens(cfg)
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

	return servidor.Correr(ctx, servidor.Nuevo(cfg.Puerto, v1, entradaLocal))
}

// validadorDeTokens elige quién firma los tokens: Auth0 o, al desarrollar, esta
// compu. En ese caso devuelve también la entrada sin Auth0.
func validadorDeTokens(cfg config.Config) (*validator.Validator, http.Handler, error) {
	if !cfg.TokensLocales() {
		tokens, err := auth.DeAuth0(cfg.Auth0Dominio, cfg.Auth0Audiencia)
		return tokens, nil, err
	}
	slog.Warn("modo desarrollo: se entra sin contraseña, con POST /local/token")
	clave, err := auth.ClaveLocal(config.RutaClaveLocal)
	if err != nil {
		return nil, nil, err
	}
	tokens, err := auth.Local(&clave.PublicKey)
	return tokens, auth.EntradaLocal(clave), err
}
