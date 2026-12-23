package config

import "testing"

func TestLeerPuerto(t *testing.T) {
	casos := []struct {
		nombre   string
		valor    string
		esperado int
		falla    bool
	}{
		{nombre: "sin definir usa 8080", valor: "", esperado: 8080},
		{nombre: "definido", valor: "9000", esperado: 9000},
		{nombre: "no es un número", valor: "abc", falla: true},
		{nombre: "cero", valor: "0", falla: true},
		{nombre: "fuera de rango", valor: "70000", falla: true},
	}

	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			cfg, err := Leer(func(string) string { return c.valor })

			if c.falla {
				if err == nil {
					t.Fatalf("Leer con PUERTO=%q no dio error", c.valor)
				}
				return
			}
			if err != nil {
				t.Fatalf("Leer con PUERTO=%q dio error: %v", c.valor, err)
			}
			if cfg.Puerto != c.esperado {
				t.Errorf("Puerto = %d, se esperaba %d", cfg.Puerto, c.esperado)
			}
		})
	}
}
