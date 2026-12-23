package administracion_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Las fechas son fijas: con time.Now(), un test cerca de la medianoche caería en
// otro día.

// vencio es el vencimiento de las cuentas de estos tests: las 0:00 del 10 de enero
// en Argentina.
var vencio = time.Date(2026, 1, 10, 3, 0, 0, 0, time.UTC)

// aLosDias es el mediodía, en Argentina, de tantos días después de vencio.
func aLosDias(dias int) time.Time { return vencio.AddDate(0, 0, dias).Add(12 * time.Hour) }

// nuevo arma el Admin como si fuera ese momento. En salida queda lo que dijo.
func nuevo(base *dbtest.Base, ahora time.Time) (a *administracion.Admin, salida *bytes.Buffer) {
	salida = &bytes.Buffer{}
	return &administracion.Admin{BD: base.Admin, Salida: salida, Ahora: ahora}, salida
}

// vencido crea un negocio cuya prueba terminó en vencio.
func vencido(t *testing.T, base *dbtest.Base) dbtest.Negocio {
	t.Helper()
	n := base.CrearNegocio(t)
	base.Ejecutar(t, `UPDATE negocios SET prueba_hasta = $2 WHERE id = $1`, n.ID, vencio)
	return n
}

// columna lee un dato del negocio, como texto.
func columna(t *testing.T, base *dbtest.Base, id uuid.UUID, nombre string) string {
	t.Helper()
	return base.Valor(t, `SELECT `+nombre+` FROM negocios WHERE id = $1`, id)
}

func existe(t *testing.T, base *dbtest.Base, id uuid.UUID) bool {
	t.Helper()
	return columna(t, base, id, "id") != ""
}

// lineaDe devuelve lo que se dijo de un negocio, o "" si no se lo nombró.
func lineaDe(salida *bytes.Buffer, id uuid.UUID) string {
	for linea := range strings.Lines(salida.String()) {
		if strings.HasPrefix(linea, id.String()) {
			return strings.TrimSpace(linea)
		}
	}
	return ""
}

// esperarBloqueo espera a que alguien quede frenado por una fila bloqueada.
func esperarBloqueo(t *testing.T, base *dbtest.Base) {
	t.Helper()
	for range 200 {
		if base.Valor(t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'`) != "0" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("nadie quedó esperando la fila")
}
