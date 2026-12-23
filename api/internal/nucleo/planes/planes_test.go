package planes

import (
	"testing"
	"time"
)

// Argentina no tiene horario de verano: siempre UTC-3.
var argentina = time.FixedZone("ART", -3*60*60)

func el(fecha string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", fecha, argentina)
	if err != nil {
		panic(err)
	}
	return t
}

func puntero(t time.Time) *time.Time { return &t }

// La matriz se escribe a mano a propósito: si alguien cambia el catálogo sin
// querer, este test falla.
func TestPuede(t *testing.T) {
	ahora := el("2026-06-15 12:00")
	matriz := map[Funcion]struct{ basico, pro, avanzado bool }{
		ExportarExcel:       {false, true, true},
		AlertasStock:        {false, true, true},
		AjusteInflacion:     {false, true, true},
		ImportarCSV:         {false, true, true},
		ActualizarPrecios:   {false, true, true},
		FlujoDeCaja:         {false, false, true},
		Integraciones:       {false, false, true},
		ComparacionPeriodos: {false, false, true},
	}
	for f, m := range matriz {
		for plan, esperado := range map[Plan]bool{Basico: m.basico, Pro: m.pro, Avanzado: m.avanzado, "": false} {
			s := Suscripcion{Plan: plan, PlanVenceEn: puntero(ahora.AddDate(0, 1, 0))}
			if got := s.Puede(f, ahora); got != esperado {
				t.Errorf("plan %q, %s = %v, se esperaba %v", plan, f, got, esperado)
			}
		}
	}
}

func TestLimites(t *testing.T) {
	ahora := el("2026-06-15 12:00")
	casos := []struct {
		plan                              Plan
		contratadas, sucursales, usuarios int
		limitado                          bool
	}{
		{Basico, 1, 1, 2, true},
		{Basico, 3, 1, 2, true}, // Básico no admite extras aunque queden contratadas de antes
		{Pro, 1, 1, 5, true},
		{Pro, 3, 3, 5, true},
		{Avanzado, 1, 2, 0, false}, // las incluidas, aunque falte cargar las contratadas
		{Avanzado, 2, 2, 0, false},
		{"", 1, 0, 0, true}, // sin plan no se puede sumar nada
	}
	for _, c := range casos {
		s := Suscripcion{Plan: c.plan, PlanVenceEn: puntero(ahora.AddDate(0, 1, 0)), SucursalesContratadas: c.contratadas}
		if got := s.MaxSucursales(ahora); got != c.sucursales {
			t.Errorf("%q con %d contratadas: %d sucursales, se esperaban %d", c.plan, c.contratadas, got, c.sucursales)
		}
		if usuarios, limitado := s.MaxUsuarios(ahora); usuarios != c.usuarios || limitado != c.limitado {
			t.Errorf("%q: %d usuarios (limitado: %v), se esperaba %d (%v)", c.plan, usuarios, limitado, c.usuarios, c.limitado)
		}
	}
}

func TestEstado(t *testing.T) {
	prueba := FinDePrueba(el("2026-06-01 18:30"), argentina)
	soloPrueba := Suscripcion{PruebaHasta: prueba}
	pago := Suscripcion{PruebaHasta: prueba, Plan: Basico, PlanVenceEn: puntero(el("2026-08-01 00:00"))}
	avanzadoEnPrueba := Suscripcion{PruebaHasta: prueba, Plan: Avanzado, PlanVenceEn: puntero(el("2026-07-10 00:00"))}
	conBaja := pago
	conBaja.BajaSolicitadaEn = puntero(el("2026-07-05 10:00"))

	casos := []struct {
		nombre      string
		s           Suscripcion
		cuando      string
		estado      Estado
		plan        Plan
		soloLectura bool
	}{
		{"recién creada", soloPrueba, "2026-06-01 18:30", EnPrueba, Pro, false},
		{"último minuto del día 30", soloPrueba, "2026-07-01 23:59", EnPrueba, Pro, false},
		{"terminó la prueba", soloPrueba, "2026-07-02 00:00", Vencida, "", true},
		{"pagó Básico durante la prueba", pago, "2026-06-15 12:00", Activa, Basico, false},
		{"contratar Avanzado en la prueba da Avanzado", avanzadoEnPrueba, "2026-06-10 12:00", Activa, Avanzado, false},
		{"último minuto pago", pago, "2026-07-31 23:59", Activa, Basico, false},
		{"venció el plan", pago, "2026-08-01 00:00", Vencida, Basico, true},
		{"pidió la baja con el plan al día", conBaja, "2026-07-10 12:00", BajaPedida, Basico, true},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			ahora := el(c.cuando)
			if got := c.s.Estado(ahora); got != c.estado {
				t.Errorf("estado = %s, se esperaba %s", got, c.estado)
			}
			if got := c.s.PlanEfectivo(ahora); got != c.plan {
				t.Errorf("plan = %q, se esperaba %q", got, c.plan)
			}
			if got := c.s.SoloLectura(ahora); got != c.soloLectura {
				t.Errorf("solo lectura = %v, se esperaba %v", got, c.soloLectura)
			}
		})
	}
}

func TestDiasVencida(t *testing.T) {
	s := Suscripcion{PruebaHasta: el("2026-01-10 00:00")}
	for cuando, esperado := range map[string]int{
		"2026-01-09 23:59": 0,
		"2026-01-10 00:00": 0,
		"2026-01-10 23:59": 0,
		"2026-01-11 00:00": 1,
		"2026-06-09 12:00": 150,
		"2026-07-09 12:00": 180,
	} {
		if got := s.DiasVencida(el(cuando), argentina); got != esperado {
			t.Errorf("%s: %d días, se esperaban %d", cuando, got, esperado)
		}
	}
}

func TestSeBorraEn(t *testing.T) {
	alDia := Suscripcion{PruebaHasta: el("2026-07-02 00:00")}
	conBaja := alDia
	conBaja.BajaSolicitadaEn = puntero(el("2026-06-10 15:00"))
	ahora := el("2026-06-15 12:00")

	if _, hay := alDia.SeBorraEn(ahora); hay {
		t.Error("una cuenta al día no se borra")
	}
	if cuando, hay := alDia.SeBorraEn(el("2026-07-05 00:00")); !hay || !cuando.Equal(el("2026-12-29 00:00")) {
		t.Errorf("vencida: %s, %v", cuando, hay)
	}
	if cuando, hay := conBaja.SeBorraEn(ahora); !hay || !cuando.Equal(el("2026-07-10 15:00")) {
		t.Errorf("con la baja pedida: %s, %v", cuando, hay)
	}
}

// La base rechaza una prueba de más de 31 días (0002_negocios.sql).
func TestFinDePruebaEntraEnElLimiteDeLaBase(t *testing.T) {
	for _, creado := range []string{"2026-06-01 00:00", "2026-06-01 23:59", "2026-12-15 12:00"} {
		if fin := FinDePrueba(el(creado), argentina); fin.After(el(creado).AddDate(0, 0, 31)) {
			t.Errorf("creado el %s, termina el %s", creado, fin)
		}
	}

	// En octubre, Madrid atrasa los relojes: el mes dura una hora más.
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	creado := time.Date(2026, 10, 1, 0, 10, 0, 0, madrid)
	if dura := FinDePrueba(creado, madrid).Sub(creado); dura != 31*24*time.Hour {
		t.Errorf("creado en Madrid justo antes del cambio de hora, dura %s", dura)
	}
}

func TestSucursalesDelPlan(t *testing.T) {
	casos := map[Plan]struct {
		incluidas int
		extra     bool
	}{Basico: {1, false}, Pro: {1, true}, Avanzado: {2, true}, "": {0, false}}
	for plan, c := range casos {
		if incluidas, extra := plan.Sucursales(); incluidas != c.incluidas || extra != c.extra {
			t.Errorf("%q incluye %d (extra: %v), se esperaba %d (%v)", plan, incluidas, extra, c.incluidas, c.extra)
		}
	}
}
