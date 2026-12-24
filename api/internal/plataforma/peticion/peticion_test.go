package peticion

import "testing"

func TestAnotarNoRepite(t *testing.T) {
	ctx, datos := ConDatos(t.Context())
	Anotar(ctx, "negocio_id", "n-1")
	Anotar(ctx, "negocio_id", "n-1") // la segunda transacción del mismo request
	Anotar(ctx, "ruta", "GET /v1/me")
	if len(datos.Campos()) != 2 {
		t.Errorf("campos = %v", datos.Campos())
	}
	Anotar(t.Context(), "sin", "datos") // no falla
}
