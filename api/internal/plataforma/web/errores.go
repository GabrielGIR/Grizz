// Package web tiene los middlewares y la escritura de errores HTTP.
package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// EscribirError responde err como application/problem+json. Si no es un
// problema.Problema, el cliente recibe un 500 genérico y el error queda en el log.
func EscribirError(w http.ResponseWriter, r *http.Request, err error) {
	var p *problema.Problema
	if !errors.As(err, &p) {
		var muyGrande *http.MaxBytesError
		if errors.As(err, &muyGrande) {
			p = problema.Nuevo(http.StatusRequestEntityTooLarge, "cuerpo_muy_grande", "el pedido es demasiado grande")
		} else {
			slog.ErrorContext(r.Context(), "error interno", "request_id", peticion.ID(r.Context()), "error", err)
			p = problema.Nuevo(http.StatusInternalServerError, "error_interno", "algo falló de nuestro lado; probá de nuevo")
		}
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Estado)
	// Si falla es porque el cliente cortó: ya no hay a quién avisarle.
	_ = json.NewEncoder(w).Encode(struct {
		Titulo    string `json:"title"`
		Estado    int    `json:"status"`
		Detalle   string `json:"detail"`
		Codigo    string `json:"codigo"`
		RequestID string `json:"request_id,omitempty"`

		VarianteID *uuid.UUID `json:"variante_id,omitempty"`
		Lista      []string   `json:"lista,omitempty"`
	}{http.StatusText(p.Estado), p.Estado, p.Detalle, p.Codigo, peticion.ID(r.Context()), p.VarianteID, p.Lista})
}
