// Package servidor arma las rutas HTTP de la API.
package servidor

import (
	"io"
	"net/http"
)

func Nuevo() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	return mux
}

// healthz no consulta la base, para no despertar a Neon (ADR-0017).
func healthz(w http.ResponseWriter, _ *http.Request) {
	io.WriteString(w, "ok")
}
