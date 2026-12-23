// Comando grizz-admin: tareas del administrador. Se conecta como
// app_migraciones, que saltea RLS, así que nunca se expone por la API.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
	"github.com/GabrielGIR/Grizz/api/migraciones"
)

const uso = `Uso: grizz-admin <tarea>

  migrar   aplica a la base las migraciones que faltan

BASE_DATOS_ADMIN_URL es la conexión de app_migraciones. Sin definir, usa la
base local de docker-compose.yml.`

func main() {
	if err := correr(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func correr(args []string) error {
	if len(args) != 1 || args[0] != "migrar" {
		return fmt.Errorf("tarea desconocida\n\n%s", uso)
	}

	corridas, err := migraciones.Aplicar(context.Background(), config.URLAdmin(os.Getenv))
	if err != nil {
		return err
	}
	for _, m := range corridas {
		fmt.Println("aplicada", m)
	}
	if len(corridas) == 0 {
		fmt.Println("la base ya estaba al día")
	}
	return nil
}
