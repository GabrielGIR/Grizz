//go:build race

package inventario_test

// Con el detector de carreras todo tarda entre tres y cinco veces más, y en CI
// además corren otros paquetes a la vez: los límites de tiempo no dicen nada.
func init() { conCarreras = true }
