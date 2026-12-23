package ventas

import "github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"

// Manejador atiende las rutas de ventas, devoluciones y promociones.
type Manejador struct {
	Acceso     *acceso.Guardia
	Inventario Inventario
}
