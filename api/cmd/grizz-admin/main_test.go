package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
)

// Todos se rechazan antes de conectarse: si alguno llegara a la base, el error
// sería otro.
func TestArgumentosMalEscritos(t *testing.T) {
	const id = "0190e3a0-0000-7000-8000-000000000000"
	for _, c := range []struct{ comando, dice string }{
		{"", "falta la tarea"},
		{"borrar-todo", "no existe la tarea"},
		{"migrar ya", "no lleva argumentos"},
		{"pendientes " + id, "no lleva argumentos"},
		{"estado", "lleva el ID"},
		{"estado 123", "no es un ID"},
		{"activar-plan " + id + " pro", "lleva el ID del negocio, el plan y el vencimiento"},
		{"activar-plan 123 pro 2027-01-31", "no es un ID"},
		{"activar-plan " + id + " pro 2027-01-31 -sucursales 0", "de 1 en adelante"},
		{"activar-plan " + id + " pro 2027-01-31 -sucursales dos", "de 1 en adelante"},
		{"activar-plan " + id + " pro 2027-01-31 2", "sobra"},
		{"activar-plan " + id + " pro 2027-01-31 -extras 2", "extras"},
		{"exportar " + id, "el archivo a crear"},
		{"exportar 123 datos.zip", "no es un ID"},
		{"avisar ya", "no lleva argumentos"},
		{"purgar confirmar", "solo lleva -confirmar"},
		{"purgar -confirmar " + id, "solo lleva -confirmar"},
		{"purgar -si", "solo lleva -confirmar"},
	} {
		err := correr(t.Context(), strings.Fields(c.comando), func(string) string { return "" }, io.Discard)
		if err == nil || !strings.Contains(err.Error(), c.dice) {
			t.Errorf("%q: error = %v, se esperaba que dijera %q", c.comando, err, c.dice)
		}
	}
}

// Un archivo que ya está no se pisa, y uno a medias no queda.
func TestExportarElArchivo(t *testing.T) {
	bd, err := pgxpool.New(t.Context(), "postgres://nadie@127.0.0.1:1/nada")
	if err != nil {
		t.Fatal(err)
	}
	defer bd.Close()
	a := &administracion.Admin{BD: bd, Salida: io.Discard}
	archivo := filepath.Join(t.TempDir(), "datos.zip")
	if err := exportar(t.Context(), a, uuid.New(), archivo); err == nil {
		t.Error("exportó sin base")
	}
	if _, err := os.Stat(archivo); !os.IsNotExist(err) {
		t.Errorf("quedó el archivo a medias: %v", err)
	}
	if err := os.WriteFile(archivo, []byte("otro"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := exportar(t.Context(), a, uuid.New(), archivo); !os.IsExist(errors.Unwrap(err)) {
		t.Errorf("error = %v", err)
	}
	if quedo, _ := os.ReadFile(archivo); string(quedo) != "otro" {
		t.Errorf("pisó el archivo: %q", quedo)
	}
}

func TestLeerPago(t *testing.T) {
	p, err := leerPago(strings.Fields("0190e3a0-0000-7000-8000-000000000000 pro 2027-01-31 -sucursales 3"))
	if err != nil || p.Plan != "pro" || p.Vence != "2027-01-31" || p.Sucursales != 3 {
		t.Errorf("pago = %+v, error = %v", p, err)
	}
}
