// Package exportacion arma el .zip con todos los datos de un negocio.
//
// Está afuera de nucleo y de modulos porque lee las tablas de los dos.
package exportacion

import "github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"

// Manejador atiende la descarga.
type Manejador struct{ Acceso *acceso.Guardia }
