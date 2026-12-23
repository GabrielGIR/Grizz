package ids

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidar(t *testing.T) {
	v7, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	ahora := time.Now()

	casos := map[string]struct {
		id       uuid.UUID
		ahora    time.Time
		esperado error
	}{
		"v7 de recién":          {v7, ahora, nil},
		"9 minutos atrasado":    {v7, ahora.Add(9 * time.Minute), nil},
		"9 minutos adelantado":  {v7, ahora.Add(-9 * time.Minute), nil},
		"11 minutos atrasado":   {v7, ahora.Add(11 * time.Minute), errReloj},
		"11 minutos adelantado": {v7, ahora.Add(-11 * time.Minute), errReloj},
		"v4":                    {uuid.New(), ahora, errVersion},
		"vacío":                 {uuid.Nil, ahora, errVersion},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			if err := Validar(c.id, c.ahora); !errors.Is(err, c.esperado) {
				t.Errorf("error = %v, se esperaba %v", err, c.esperado)
			}
		})
	}
}
