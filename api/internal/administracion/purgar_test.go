package administracion_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/negociotest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

const pedirBaja = `UPDATE negocios SET baja_solicitada_en = $2 WHERE id = $1`

func TestQueSePurga(t *testing.T) {
	base := dbtest.Nueva(t)
	for _, c := range []struct {
		nombre string
		dias   int // desde que venció
		aviso  int // en qué día se le avisó; 0 si no se le avisó
		baja   int // en qué día pidió la baja; 0 si no la pidió
		borra  bool
		dice   string
	}{
		{"al día 179", 179, 140, 0, false, ""},
		{"al día 180, con el aviso", 180, 150, 0, true, "borrado"},
		{"al día 180, avisado hace 29 días", 180, 151, 0, false, "se le avisó hace poco"},
		{"tarde, pero avisado hace 30 días", 230, 200, 0, true, "borrado"},
		{"al día 300, sin aviso", 300, 0, 0, false, "todavía no se le avisó"},
		{"baja pedida hace 29 días", 60, 0, 31, false, ""},
		{"baja pedida hace 30 días", 60, 0, 30, true, "borrado"},
		{"se arrepintió de la baja y sigue vencido", 60, 0, 0, false, ""},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			n := vencido(t, base)
			if c.aviso != 0 {
				base.Ejecutar(t, `UPDATE negocios SET aviso_borrado_en = $2 WHERE id = $1`, n.ID, aLosDias(c.aviso))
			}
			if c.baja != 0 {
				base.Ejecutar(t, pedirBaja, n.ID, aLosDias(c.baja))
			}
			a, salida := nuevo(base, aLosDias(c.dias))
			if err := a.Purgar(t.Context(), true, n.ID); err != nil {
				t.Fatal(err)
			}
			if existe(t, base, n.ID) == c.borra {
				t.Errorf("se borró = %v, se esperaba %v", !c.borra, c.borra)
			}
			if linea := lineaDe(salida, n.ID); !strings.Contains(linea, c.dice) || (linea == "") != (c.dice == "") {
				t.Errorf("de él dice %q, se esperaba %q", linea, c.dice)
			}
		})
	}
}

func TestSinConfirmarNoBorra(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	base.Ejecutar(t, pedirBaja, n.ID, vencio)
	a, salida := nuevo(base, aLosDias(60))
	if err := a.Purgar(t.Context(), false, n.ID); err != nil {
		t.Fatal(err)
	}
	if !existe(t, base, n.ID) {
		t.Error("lo borró sin confirmar")
	}
	if !strings.Contains(lineaDe(salida, n.ID), "se borraría") || !strings.Contains(salida.String(), "no se borró nada") {
		t.Errorf("dijo:\n%s", salida)
	}
}

// Las claves foráneas entre tablas no tienen CASCADE: que el DELETE ande depende de
// que todas lleguen a negocios. Con una tabla nueva, negociotest obliga a sumarla.
func TestPurgarBorraTodoYSoloEso(t *testing.T) {
	base := dbtest.Nueva(t)
	n, otro := vencido(t, base), vencido(t, base)
	datos := negociotest.Llenar(t, base, n)
	negociotest.Llenar(t, base, otro)
	delOtro := negociotest.Contar(t, base, otro.ID)

	// Del negocio que se borra: una persona trabajó también en el otro, y otra
	// registró algo ahí. Las dos se quedan.
	enLosDos, _ := n.CrearMiembro(t, "encargado", datos.SucursalID)
	base.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por, baja_en)
		SELECT $1, $2, $3, 'empleado', id, creado_por, now() FROM sucursales WHERE negocio_id = $2 LIMIT 1`, dbtest.NuevoID(t), otro.ID, enLosDos)
	registro, _ := n.CrearMiembro(t, "encargado", datos.SucursalID)
	base.Ejecutar(t, `INSERT INTO proveedores (id, negocio_id, nombre, creado_por) VALUES ($1, $2, 'Otro mayorista', $3)`,
		dbtest.NuevoID(t), otro.ID, registro)
	delOtro["membresias"]++
	delOtro["proveedores"]++

	base.Ejecutar(t, pedirBaja, n.ID, vencio)
	a, salida := nuevo(base, aLosDias(60))
	if err := a.Purgar(t.Context(), true, n.ID, otro.ID); err != nil {
		t.Fatal(err)
	}

	if existe(t, base, n.ID) {
		t.Error("el negocio sigue")
	}
	for tabla, filas := range negociotest.Contar(t, base, n.ID) {
		if filas != 0 {
			t.Errorf("quedaron %d filas en %s", filas, tabla)
		}
	}
	if quedo := negociotest.Contar(t, base, otro.ID); !maps.Equal(quedo, delOtro) {
		t.Errorf("cambió el otro negocio: tenía %v, tiene %v", delOtro, quedo)
	}

	sub := func(id uuid.UUID) string { return "test|" + id.String() } // como los arma dbtest
	for _, c := range []struct {
		quien string
		id    uuid.UUID
		queda bool
	}{
		{"el dueño", n.DuenoID, false},
		{"el empleado", datos.EmpleadoID, false},
		{"quien también trabajó en otro", enLosDos, true},
		{"quien registró algo en otro", registro, true},
	} {
		if queda := base.Valor(t, `SELECT id FROM usuarios WHERE id = $1`, c.id) != ""; queda != c.queda {
			t.Errorf("%s quedó = %v, se esperaba %v", c.quien, queda, c.queda)
		}
		if dicho := strings.Contains(salida.String(), sub(c.id)); dicho == c.queda {
			t.Errorf("%s está en la lista de Auth0 = %v", c.quien, dicho)
		}
	}
	// El log no puede quedar con los datos que se acaban de borrar.
	if strings.Contains(salida.String(), "Negocio de prueba") || strings.Contains(salida.String(), "@ejemplo.com") {
		t.Errorf("la salida nombra a alguien:\n%s", salida)
	}
}

// Eligió un plan después del aviso, como le pedía el email, y todavía nadie registró
// el pago. Se cumple el plazo igual, pero la demora no es de él.
func TestPurgarEsperaALosQueEligieronPlan(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	base.Ejecutar(t, `UPDATE negocios SET aviso_borrado_en = $2 WHERE id = $1`, n.ID, vencio)
	a, salida := nuevo(base, aLosDias(200))
	if err := a.Purgar(t.Context(), false, n.ID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lineaDe(salida, n.ID), "se borraría") {
		t.Fatalf("sin un plan elegido tenía que borrarse:\n%s", salida)
	}

	base.Ejecutar(t, elegir, n.ID, "pro", 1)
	salida.Reset()
	if err := a.Purgar(t.Context(), true, n.ID); err != nil {
		t.Fatal(err)
	}
	if !existe(t, base, n.ID) || !strings.Contains(lineaDe(salida, n.ID), "falta activarlo") {
		t.Errorf("quedó = %v, y dijo:\n%s", existe(t, base, n.ID), salida)
	}
}

// Corrida desde un workflow, las cuentas van a un archivo: en el log queda solo
// cuántas son.
func TestLasCuentasDeAuth0VanAparte(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	base.Ejecutar(t, pedirBaja, n.ID, vencio)
	a, salida := nuevo(base, aLosDias(60))
	var cuentas strings.Builder
	a.Cuentas = &cuentas
	if err := a.Purgar(t.Context(), true, n.ID); err != nil {
		t.Fatal(err)
	}
	if sub := n.Dueno.Sub; cuentas.String() != sub+"\n" || strings.Contains(salida.String(), sub) {
		t.Errorf("las cuentas: %q; el log:\n%s", cuentas.String(), salida)
	}
	if !strings.Contains(salida.String(), "para borrar en Auth0: 1") {
		t.Errorf("el log no dice cuántas:\n%s", salida)
	}
}

func TestUnErrorNoFrenaLaPurga(t *testing.T) {
	base := dbtest.Nueva(t)
	falla, sigue := vencido(t, base), vencido(t, base)
	for _, n := range []dbtest.Negocio{falla, sigue} {
		base.Ejecutar(t, pedirBaja, n.ID, vencio)
	}
	base.Ejecutar(t, `CREATE FUNCTION fallar() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'falla a propósito'; END $$`)
	base.Ejecutar(t, `CREATE TRIGGER fallar BEFORE DELETE ON negocios FOR EACH ROW WHEN (OLD.id = '`+falla.ID.String()+`') EXECUTE FUNCTION fallar()`)
	defer base.Ejecutar(t, `DROP FUNCTION fallar CASCADE`)

	a, salida := nuevo(base, aLosDias(60))
	err := a.Purgar(t.Context(), true, falla.ID, sigue.ID)
	if err == nil || !strings.Contains(err.Error(), falla.ID.String()) {
		t.Errorf("error = %v: no dice cuál falló", err)
	}
	if !existe(t, base, falla.ID) || existe(t, base, sigue.ID) {
		t.Error("tenía que borrar solo al segundo")
	}
	if !strings.Contains(lineaDe(salida, falla.ID), "no se pudo") {
		t.Errorf("no dice qué pasó:\n%s", salida)
	}
	if base.Valor(t, `SELECT id FROM usuarios WHERE id = $1`, falla.DuenoID) == "" {
		t.Error("borró al dueño del que falló")
	}
}

// El dueño cancela la baja justo cuando corre la purga.
func TestArrepentirseDuranteLaPurga(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	base.Ejecutar(t, pedirBaja, n.ID, vencio)

	tx, err := base.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `UPDATE negocios SET baja_solicitada_en = NULL WHERE id = $1`, n.ID); err != nil {
		t.Fatal(err)
	}
	a, salida := nuevo(base, aLosDias(60))
	resultado := make(chan error, 1)
	go func() { resultado <- a.Purgar(t.Context(), true, n.ID) }()
	esperarBloqueo(t, base)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-resultado; err != nil {
		t.Error(err)
	}
	if !existe(t, base, n.ID) {
		t.Error("lo borró igual")
	}
	if !strings.Contains(lineaDe(salida, n.ID), "cambió mientras") {
		t.Errorf("dijo:\n%s", salida)
	}
}
