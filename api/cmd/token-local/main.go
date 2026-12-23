// Comando token-local: imprime un token para probar la API en esta compu, sin
// Auth0. Solo lo acepta una API que corra con la misma clave local.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
)

func main() {
	email := flag.String("email", "gabriel@ejemplo.com", "email de la persona; cada email es un usuario distinto")
	nombre := flag.String("nombre", "Gabriel", "nombre de la persona")
	flag.Parse()

	clave, err := auth.ClaveLocal(config.RutaClaveLocal)
	if err == nil {
		var token string
		token, err = auth.FirmarLocal(clave, auth.Identidad{
			Sub: "local|" + *email, Email: *email, Nombre: *nombre,
		}, 12*time.Hour)
		fmt.Println(token)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
