package administracion_test

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// app_migraciones saltea RLS: acá lo único que separa a un negocio de otro es el
// filtro de cada consulta.
func TestExportar(t *testing.T) {
	base := dbtest.Nueva(t)
	n, otro := vencido(t, base), vencido(t, base)
	n.CrearSucursal(t, "Centro")
	otro.CrearSucursal(t, "Ajena")

	a, salida := nuevo(base, aLosDias(1))
	var destino bytes.Buffer
	if err := a.Exportar(t.Context(), n.ID, &destino); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida.String(), "exportado") {
		t.Errorf("dijo %q", salida)
	}
	z, err := zip.NewReader(bytes.NewReader(destino.Bytes()), int64(destino.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var todo strings.Builder
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(&todo, r); err != nil {
			t.Fatal(err)
		}
	}
	for _, dice := range []string{n.ID.String(), n.Dueno.Email, "Centro", "exportados el 11/01/2026 12:00"} {
		if !strings.Contains(todo.String(), dice) {
			t.Errorf("falta %q", dice)
		}
	}
	for _, ajeno := range []string{otro.ID.String(), otro.Dueno.Email, "Ajena"} {
		if strings.Contains(todo.String(), ajeno) {
			t.Errorf("salió %q, que es de otro negocio", ajeno)
		}
	}

	destino.Reset()
	if err := a.Exportar(t.Context(), uuid.New(), &destino); err == nil || destino.Len() != 0 {
		t.Errorf("un negocio que no existe: error = %v, %d bytes", err, destino.Len())
	}
}
