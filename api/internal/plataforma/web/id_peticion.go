package web

import "net/http"

// IDPeticion le pone a cada request un ID propio. Con ese ID se busca en el log
// lo que pasó en un request que falló.
func IDPeticion(siguiente http.Handler) http.Handler {
	// TODO(Gabriel): punto 5. Ver docs/guias/tareas/05-middleware-request-id.md.
	return siguiente
}
