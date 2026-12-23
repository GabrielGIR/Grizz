// Package config lee la configuración de la API desde variables de entorno.
package config

import (
	"fmt"
	"strconv"
)

// Config es la configuración de la API, ya validada.
type Config struct {
	Puerto int
}

// Leer arma la configuración. Recibe la función que lee cada variable
// (en producción, os.Getenv) para poder probarla sin tocar el entorno real.
func Leer(variable func(string) string) (Config, error) {
	cfg := Config{Puerto: 8080} // el puerto que espera Lambda Web Adapter (ADR-0011)

	if v := variable("PUERTO"); v != "" {
		puerto, err := strconv.Atoi(v)
		if err != nil || puerto < 1 || puerto > 65535 {
			return Config{}, fmt.Errorf("PUERTO inválido: %q (va de 1 a 65535)", v)
		}
		cfg.Puerto = puerto
	}

	return cfg, nil
}
