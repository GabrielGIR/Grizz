package servidor

import "net/http"

// rutas asocia cada ruta con el handler que la atiende.
func rutas() http.Handler {
	mux := http.NewServeMux()

	// TODO(Gabriel): punto 1, GET /healthz. Ver docs/plan-de-trabajo.md.

	return mux
}
