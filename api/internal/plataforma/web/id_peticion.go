package web

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
)

// IDPeticion le pone a cada request un ID propio, que va en el log, en los
// errores y en la cabecera X-Request-Id. Con ese ID se busca qué pasó en un
// request que falló.
//
// No se acepta el que mande el cliente: podría repetirlo y ensuciar el log.
func IDPeticion(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		// Antes de seguir: cuando el handler empieza a responder ya no se
		// pueden agregar cabeceras.
		w.Header().Set("X-Request-Id", id)
		siguiente.ServeHTTP(w, r.WithContext(peticion.ConID(r.Context(), id)))
	})
}
