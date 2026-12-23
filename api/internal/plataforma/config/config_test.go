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

func TestLeerEnAWSNoUsaValoresLocales(t *testing.T) {
	completo := map[string]string{
		"AWS_LAMBDA_FUNCTION_NAME": "grizz-api",
		"BASE_DATOS_URL":           "postgres://neon",
		"AUTH0_DOMINIO":            "grizz.us.auth0.com",
		"AUTH0_AUDIENCIA":          "https://api.grizz",
	}
	cfg, err := Leer(func(v string) string { return completo[v] })
	if err != nil {
		t.Fatalf("con todas las variables dio error: %v", err)
	}
	if cfg.TokensLocales() {
		t.Error("en AWS acepta tokens locales")
	}

	for _, falta := range []string{"BASE_DATOS_URL", "AUTH0_DOMINIO", "AUTH0_AUDIENCIA"} {
		t.Run("sin "+falta, func(t *testing.T) {
			_, err := Leer(func(v string) string {
				if v == falta {
					return ""
				}
				return completo[v]
			})
			if err == nil {
				t.Errorf("sin %s arrancó igual", falta)
			}
		})
	}
}

func TestLeerEnLocal(t *testing.T) {
	cfg, err := Leer(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.TokensLocales() || cfg.BaseDatosURL != urlLocal {
		t.Errorf("sin variables no quedó la configuración local: %+v", cfg)
	}
}

func TestLeerAuth0Incompleto(t *testing.T) {
	for nombre, entorno := range map[string]map[string]string{
		"falta la audiencia":   {"AUTH0_DOMINIO": "grizz.us.auth0.com"},
		"falta el dominio":     {"AUTH0_AUDIENCIA": "https://api.grizz"},
		"dominio con https://": {"AUTH0_DOMINIO": "https://grizz.us.auth0.com", "AUTH0_AUDIENCIA": "x"},
	} {
		t.Run(nombre, func(t *testing.T) {
			if _, err := Leer(func(v string) string { return entorno[v] }); err == nil {
				t.Error("no dio error")
			}
		})
	}
}
