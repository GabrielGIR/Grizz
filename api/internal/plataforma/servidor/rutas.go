package servidor

import "net/http"

// rutas asocia cada ruta que no es de /v1 con el handler que la atiende.
func rutas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", vive)
	return mux
}

// vive responde que el servidor levantó. No toca la base a propósito: cada
// consulta despertaría a Neon.
func vive(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
