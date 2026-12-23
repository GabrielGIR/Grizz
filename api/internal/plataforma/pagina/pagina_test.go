package pagina

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCortarYLeer(t *testing.T) {
	type fila struct {
		cuando time.Time
		id     uuid.UUID
	}
	var filas []fila
	for i := range 3 {
		filas = append(filas, fila{time.Date(2026, 11, 1, 12, 0, 0, i*1000, time.UTC), uuid.New()})
	}
	cursor := func(f fila) Cursor { return PorFecha(f.cuando, f.id) }

	if todas, sigue := Cortar(filas, 3, cursor); len(todas) != 3 || sigue != nil {
		t.Errorf("con lugar para todas: %d filas y cursor %v", len(todas), sigue)
	}
	pagina, sigue := Cortar(filas, 2, cursor)
	if len(pagina) != 2 || sigue == nil {
		t.Fatalf("con lugar para dos: %d filas y cursor %v", len(pagina), sigue)
	}
	// El cursor tiene que volver exacto: si perdiera los microsegundos, se
	// repetirían o faltarían filas.
	cuando, id, err := LeerPorFecha(sigue)
	if err != nil || !cuando.Equal(filas[1].cuando) || *id != filas[1].id {
		t.Errorf("LeerPorFecha = %v, %v, %v", cuando, id, err)
	}
}

func TestLeerCursorInvalido(t *testing.T) {
	vacio, inventado, sinFecha := "", "no es un cursor", "eyJjIjoieCIsImkiOiIwMTkzNGYxMC0wMDAwLTcwMDAtODAwMC0wMDAwMDAwMDAwMDAifQ"
	if cuando, _, err := LeerPorFecha(&vacio); cuando != nil || err != nil {
		t.Errorf("sin cursor: %v, %v", cuando, err)
	}
	for _, texto := range []*string{&inventado, &sinFecha} {
		if _, _, err := LeerPorFecha(texto); !errors.Is(err, errCursor) {
			t.Errorf("%q: %v", *texto, err)
		}
	}
}
