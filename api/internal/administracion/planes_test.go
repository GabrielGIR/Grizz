package administracion_test

import (
	"strings"
	"testing"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

const elegir = `UPDATE negocios SET plan_elegido = $2, sucursales_elegidas = $3, plan_elegido_en = now() WHERE id = $1`

func TestActivarPlan(t *testing.T) {
	base := dbtest.Nueva(t)
	n := base.CrearNegocio(t) // en prueba
	base.Ejecutar(t, elegir, n.ID, "pro", 3)
	base.Ejecutar(t, `UPDATE negocios SET aviso_borrado_en = now() WHERE id = $1`, n.ID)
	ahora := time.Now()
	a, salida := nuevo(base, ahora)

	vence := ahora.AddDate(0, 1, 0).Format(time.DateOnly)
	if err := a.ActivarPlan(t.Context(), administracion.Pago{NegocioID: n.ID, Plan: planes.Pro, Vence: vence}); err != nil {
		t.Fatal(err)
	}

	if got := base.Valor(t, `SELECT plan || ' ' || sucursales_contratadas || ' ' || (prueba_hasta <= $2) || ' ' ||
			num_nonnulls(plan_elegido, sucursales_elegidas, plan_elegido_en, aviso_borrado_en)
		FROM negocios WHERE id = $1`, n.ID, ahora); got != "pro 3 true 0" {
		t.Errorf("quedó %q: plan, sucursales, si terminó la prueba y columnas sin limpiar", got)
	}
	// Hasta el final de ese día en la zona del negocio, no en UTC.
	if got := columna(t, base, n.ID, "to_char((plan_vence_en - interval '1 second') AT TIME ZONE zona_horaria, 'YYYY-MM-DD HH24:MI:SS')"); got != vence+" 23:59:59" {
		t.Errorf("vence %s, se esperaba el final del %s", got, vence)
	}
	antes, despues, _ := strings.Cut(salida.String(), "Después:")
	if !strings.Contains(antes, "en_prueba") || !strings.Contains(antes, "pro con 3 sucursales") || !strings.Contains(despues, "activa") {
		t.Errorf("no muestra el antes y el después:\n%s", salida)
	}
}

func TestSucursalesContratadas(t *testing.T) {
	base := dbtest.Nueva(t)
	for _, c := range []struct {
		nombre    string
		elegido   string // "" si el dueño no eligió
		elegidas  int
		plan      planes.Plan
		pedidas   int32
		esperadas string
	}{
		{"las que eligió el dueño", "pro", 3, planes.Pro, 0, "3"},
		{"lo que se pagó le gana a lo elegido", "pro", 3, planes.Pro, 2, "2"},
		{"lo elegido era para otro plan", "pro", 3, planes.Avanzado, 0, "2"},
		{"las incluidas en Básico", "", 0, planes.Basico, 0, "1"},
		{"las incluidas en Pro", "", 0, planes.Pro, 0, "1"},
		{"las incluidas en Avanzado", "", 0, planes.Avanzado, 0, "2"},
		{"eligió menos de las que incluye", "avanzado", 1, planes.Avanzado, 0, "2"},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			n := vencido(t, base)
			if c.elegido != "" {
				base.Ejecutar(t, elegir, n.ID, c.elegido, c.elegidas)
			}
			a, _ := nuevo(base, aLosDias(5))
			// Vence el mismo día: todavía sirve hasta la medianoche.
			if err := a.ActivarPlan(t.Context(), administracion.Pago{NegocioID: n.ID, Plan: c.plan, Vence: "2026-01-15", Sucursales: c.pedidas}); err != nil {
				t.Fatal(err)
			}
			if got := columna(t, base, n.ID, "sucursales_contratadas"); got != c.esperadas {
				t.Errorf("quedaron %s contratadas, se esperaban %s", got, c.esperadas)
			}
		})
	}
}

func TestActivarPlanRechaza(t *testing.T) {
	base := dbtest.Nueva(t)
	// El negocio tiene dos sucursales y tres personas: entra en Pro con dos.
	lleno := vencido(t, base)
	centro := lleno.CrearSucursal(t, "Centro")
	lleno.CrearSucursal(t, "Norte")
	for _, rol := range []string{"encargado", "empleado", "empleado"} {
		lleno.CrearMiembro(t, rol, centro)
	}
	// Estos no cuentan: una archivada, una persona dada de baja y el dueño.
	archivada := lleno.CrearSucursal(t, "Vieja")
	seFue, _ := lleno.CrearMiembro(t, "empleado", centro)
	base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, archivada)
	base.Ejecutar(t, `UPDATE membresias SET baja_en = now() WHERE usuario_id = $1`, seFue)

	conBaja := vencido(t, base)
	base.Ejecutar(t, `UPDATE negocios SET baja_solicitada_en = $2 WHERE id = $1`, conBaja.ID, vencio)

	pago := func(plan planes.Plan, vence string, sucursales int32) administracion.Pago {
		return administracion.Pago{NegocioID: lleno.ID, Plan: plan, Vence: vence, Sucursales: sucursales}
	}
	for _, c := range []struct {
		nombre string
		pago   administracion.Pago
		dice   []string
	}{
		{"un plan que no existe", pago("premium", "2027-01-31", 0), []string{"no existe el plan"}},
		{"una fecha mal escrita", pago(planes.Pro, "31/01/2027", 2), []string{"no es una fecha"}},
		{"un vencimiento pasado", pago(planes.Pro, "2026-01-14", 2), []string{"ya pasó"}},
		{"Básico no admite sucursales extra", pago(planes.Basico, "2027-01-31", 2), []string{"van 1"}},
		{"Avanzado incluye dos", pago(planes.Avanzado, "2027-01-31", 1), []string{"van 2"}},
		{"sobran sucursales y personas", pago(planes.Basico, "2027-01-31", 0),
			[]string{"2 sucursales activas y entran 1", "Centro", "Norte", "3 personas además del dueño y entran 2"}},
		{"sobra una sucursal", pago(planes.Pro, "2027-01-31", 0), []string{"2 sucursales activas y entran 1"}},
		{"pidió la baja", administracion.Pago{NegocioID: conBaja.ID, Plan: planes.Pro, Vence: "2027-01-31"}, []string{"pidió la baja el 10/01/2026"}},
		{"no existe", administracion.Pago{NegocioID: dbtest.NuevoID(t), Plan: planes.Pro, Vence: "2027-01-31"}, []string{"no hay ningún negocio"}},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			a, _ := nuevo(base, aLosDias(5)) // 15 de enero
			err := a.ActivarPlan(t.Context(), c.pago)
			if err == nil {
				t.Fatal("lo activó")
			}
			for _, texto := range c.dice {
				if !strings.Contains(err.Error(), texto) {
					t.Errorf("no dice %q: %v", texto, err)
				}
			}
			if plan := columna(t, base, c.pago.NegocioID, "plan"); plan != "" {
				t.Errorf("quedó con el plan %s", plan)
			}
		})
	}

	a, _ := nuevo(base, aLosDias(5))
	if err := a.ActivarPlan(t.Context(), pago(planes.Pro, "2027-01-31", 2)); err != nil {
		t.Errorf("en Pro con dos sucursales entra: %v", err)
	}
}

// Mientras se activa Básico, el dueño abre su segunda sucursal: una de las dos
// cosas tiene que esperar a la otra.
func TestActivarPlanMientrasSeAbreUnaSucursal(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	n.CrearSucursal(t, "Centro")

	tx, err := base.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `SELECT FROM negocios WHERE id = $1 FOR UPDATE`, n.ID); err != nil {
		t.Fatal(err)
	}

	resultado := make(chan error, 1)
	go func() {
		a, _ := nuevo(base, aLosDias(5))
		resultado <- a.ActivarPlan(t.Context(), administracion.Pago{NegocioID: n.ID, Plan: planes.Basico, Vence: "2027-01-31"})
	}()
	esperarBloqueo(t, base)
	if _, err := tx.Exec(t.Context(), `INSERT INTO sucursales (id, negocio_id, numero, nombre, creado_por) VALUES ($1, $2, 2, 'Norte', $3)`,
		dbtest.NuevoID(t), n.ID, n.DuenoID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-resultado; err == nil || !strings.Contains(err.Error(), "2 sucursales") {
		t.Errorf("error = %v: no vio la sucursal nueva", err)
	}
}

func TestPendientes(t *testing.T) {
	base := dbtest.Nueva(t)
	eligio, conBaja, nada := base.CrearNegocio(t), base.CrearNegocio(t), base.CrearNegocio(t)
	base.Ejecutar(t, `UPDATE negocios SET nombre = E'Ñandú\nfalso' WHERE id = $1`, eligio.ID)
	base.Ejecutar(t, elegir, eligio.ID, "pro", 3)
	base.Ejecutar(t, elegir, conBaja.ID, "pro", 1)
	base.Ejecutar(t, `UPDATE negocios SET baja_solicitada_en = now() WHERE id = $1`, conBaja.ID)

	a, salida := nuevo(base, time.Now())
	if err := a.Pendientes(t.Context()); err != nil {
		t.Fatal(err)
	}
	if linea := lineaDe(salida, eligio.ID); !strings.Contains(linea, `"Ñandú\nfalso"`) || !strings.Contains(linea, eligio.Dueno.Email) {
		t.Errorf("del que eligió dice %q", linea)
	}
	if !strings.Contains(salida.String(), "eligió pro con 3 sucursales el "+time.Now().In(argentina(t)).Format("02/01/2006")) {
		t.Errorf("no dice qué eligió:\n%s", salida)
	}
	if lineaDe(salida, conBaja.ID) != "" || lineaDe(salida, nada.ID) != "" {
		t.Errorf("lista a quien no hay que cobrarle:\n%s", salida)
	}
}

func TestEstado(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	n.CrearMiembro(t, "empleado", n.CrearSucursal(t, "Centro"))
	base.Ejecutar(t, `UPDATE negocios SET plan = 'pro', plan_vence_en = $2, aviso_borrado_en = $3 WHERE id = $1`,
		n.ID, vencio.AddDate(0, 0, 1), aLosDias(170))

	a, salida := nuevo(base, aLosDias(175))
	if err := a.Estado(t.Context(), n.ID); err != nil {
		t.Fatal(err)
	}
	for _, texto := range []string{
		n.Dueno.Email, "vencida", "pro hasta el 10/01/2026", "sucursales  1 de 1", "personas    1 de 5",
		"avisado     el 29/06/2026", "se borra    desde el 29/07/2026", // 30 días después del aviso
	} {
		if !strings.Contains(salida.String(), texto) {
			t.Errorf("no dice %q:\n%s", texto, salida)
		}
	}
	if err := a.Estado(t.Context(), dbtest.NuevoID(t)); err == nil {
		t.Error("mostró un negocio que no existe")
	}
}

func argentina(t *testing.T) *time.Location {
	t.Helper()
	zona, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatal(err)
	}
	return zona
}
