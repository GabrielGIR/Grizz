// Package web tiene los middlewares y la escritura de errores HTTP.
package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// EscribirError responde err como application/problem+json. Si no es un
// problema.Problema, el cliente recibe un 500 genérico y el error queda en el log.
func EscribirError(w http.ResponseWriter, r *http.Request, err error) {
	var p *problema.Problema
	if !errors.As(err, &p) {
		var muyGrande *http.MaxBytesError
		var pg *pgconn.PgError
		switch {
		case errors.As(err, &muyGrande):
			p = problema.Nuevo(http.StatusRequestEntityTooLarge, "cuerpo_muy_grande", "el pedido es demasiado grande")
		// Dos cosas que el contrato deja pasar y Postgres no: un texto con el
		// carácter nulo, y una cuenta que no entra en la columna. Se traducen acá
		// para no repetirlo en cada operación.
		case errors.As(err, &pg) && pg.Code == "22021":
			p = problema.Nuevo(http.StatusBadRequest, "pedido_invalido", "un texto tiene un carácter que no se puede guardar")
		case errors.As(err, &pg) && pg.Code == "22003":
			p = problema.Nuevo(http.StatusUnprocessableEntity, "numero_muy_grande", "el resultado es un número demasiado grande para guardarlo")
		default:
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
