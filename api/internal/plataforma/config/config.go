// Package config lee la configuración de la API desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	urlLocal      = "postgres://app_api:local@localhost:5433/grizz"
	urlAdminLocal = "postgres://app_migraciones:local@localhost:5433/grizz"

	// RutaClaveLocal es donde se guarda la clave que firma los tokens locales.
	// Es relativa a api/, desde donde se corren los comandos, y git la ignora.
	RutaClaveLocal = ".local/clave.pem"
)

// Config es la configuración de la API, ya validada.
type Config struct {
	Puerto       int
	BaseDatosURL string // con el rol app_api

	// Vacíos en desarrollo: se usan los tokens de cmd/token-local.
	Auth0Dominio   string
	Auth0Audiencia string
}

// TokensLocales dice si la API acepta tokens firmados en esta compu.
func (c Config) TokensLocales() bool { return c.Auth0Dominio == "" }

// Leer arma la configuración. Recibe la función que lee cada variable
// (en producción, os.Getenv) para poder probarla sin tocar el entorno real.
//
// En una compu todo tiene un valor por defecto. En AWS no hay ninguno: si falta
// una variable la API no arranca, en lugar de arrancar con algo inseguro.
func Leer(variable func(string) string) (Config, error) {
	cfg := Config{
		Puerto:         8080, // el puerto que espera Lambda Web Adapter (ADR-0011)
		BaseDatosURL:   variable("BASE_DATOS_URL"),
		Auth0Dominio:   variable("AUTH0_DOMINIO"),
		Auth0Audiencia: variable("AUTH0_AUDIENCIA"),
	}

	if v := variable("PUERTO"); v != "" {
		puerto, err := strconv.Atoi(v)
		if err != nil || puerto < 1 || puerto > 65535 {
			return Config{}, fmt.Errorf("PUERTO inválido: %q (va de 1 a 65535)", v)
		}
		cfg.Puerto = puerto
	}

	// Lambda define esta variable siempre: no hay que acordarse de ponerla.
	if variable("AWS_LAMBDA_FUNCTION_NAME") != "" {
		if cfg.BaseDatosURL == "" || cfg.Auth0Dominio == "" || cfg.Auth0Audiencia == "" {
			return Config{}, errors.New("en AWS son obligatorias BASE_DATOS_URL, AUTH0_DOMINIO y AUTH0_AUDIENCIA")
		}
	}
	if (cfg.Auth0Dominio == "") != (cfg.Auth0Audiencia == "") {
		return Config{}, errors.New("AUTH0_DOMINIO y AUTH0_AUDIENCIA van juntas: falta una")
	}
	if strings.Contains(cfg.Auth0Dominio, "/") {
		return Config{}, fmt.Errorf("AUTH0_DOMINIO va sin https:// ni barras: %q", cfg.Auth0Dominio)
	}
	if cfg.BaseDatosURL == "" {
		cfg.BaseDatosURL = urlLocal
	}
	return cfg, nil
}

// URLAdmin devuelve la conexión de app_migraciones, para grizz-admin.
func URLAdmin(variable func(string) string) string {
	if url := variable("BASE_DATOS_ADMIN_URL"); url != "" {
		return url
	}
	return urlAdminLocal
}
