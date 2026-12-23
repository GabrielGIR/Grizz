package main

import (
	"io"
	"strings"
	"testing"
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

func TestLeerPago(t *testing.T) {
	p, err := leerPago(strings.Fields("0190e3a0-0000-7000-8000-000000000000 pro 2027-01-31 -sucursales 3"))
	if err != nil || p.Plan != "pro" || p.Vence != "2027-01-31" || p.Sucursales != 3 {
		t.Errorf("pago = %+v, error = %v", p, err)
	}
}
