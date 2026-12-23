package externos_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/externos"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Las direcciones que tiene que pedir la tarea.
const (
	oficial         = "dolarapi.com/v1/dolares/oficial"
	blue            = "dolarapi.com/v1/dolares/blue"
	oficialRespaldo = "api.argentinadatos.com/v1/cotizaciones/dolares/oficial"
	blueRespaldo    = "api.argentinadatos.com/v1/cotizaciones/dolares/blue"
	ipc             = "apis.datos.gob.ar/series/api/series?ids=148.3_INIVELNAL_DICI_M_26&format=json&limit=1000"
)

// internet contesta en lugar de las fuentes reales: qué devuelve cada dirección.
// La que no está responde 503, como un servicio caído.
type internet map[string]string

// desvio manda todos los pedidos al servidor de prueba, y le deja saber para
// quién eran.
type desvio struct{ servidor *httptest.Server }

func (d desvio) RoundTrip(r *http.Request) (*http.Response, error) {
	otro := r.Clone(r.Context())
	otro.Host = r.URL.Host
	otro.URL.Scheme = "http"
	otro.URL.Host = d.servidor.Listener.Addr().String()
	return http.DefaultTransport.RoundTrip(otro)
}

func montar(t *testing.T, respuestas internet) (*dbtest.Base, *externos.Tarea) {
	t.Helper()
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo, hay := respuestas[r.Host+r.URL.RequestURI()]
		if !hay {
			http.Error(w, "caído", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, cuerpo)
	}))
	t.Cleanup(servidor.Close)

	base := dbtest.Nueva(t)
	base.Ejecutar(t, `DELETE FROM cotizaciones_dolar`)
	base.Ejecutar(t, `DELETE FROM ipc_mensual`)
	// Con app_datos y no con el dueño de las tablas: así se prueba también que le
	// alcanzan los permisos.
	tarea := externos.Nueva(strings.Replace(base.URL, "app_api", "app_datos", 1))
	tarea.Cliente.Transport = desvio{servidor}
	return base, tarea
}

// Las fechas dependen de hoy, porque la tarea busca los últimos días.
func hace(dias int) string {
	return time.Now().In(time.FixedZone("ART", -3*60*60)).AddDate(0, 0, -dias).Format(time.DateOnly)
}

func ultima(fecha, compra, venta string) string {
	return fmt.Sprintf(`{"casa": "oficial", "compra": %s, "venta": %s, "fechaActualizacion": "%sT23:30:00.000-03:00"}`, compra, venta, fecha)
}

func historial(filas ...string) string { return "[" + strings.Join(filas, ",") + "]" }

func fila(fecha, compra, venta string) string {
	return fmt.Sprintf(`{"casa": "oficial", "fecha": "%s", "compra": %s, "venta": %s}`, fecha, compra, venta)
}

func indices(filas string) string { return `{"data": [` + filas + `], "count": 3, "meta": []}` }

// todoBien son las cinco fuentes andando.
func todoBien() internet {
	return internet{
		oficial:         ultima(hace(0), "1400", "1450.50"),
		blue:            ultima(hace(0), "1480", "1500"),
		oficialRespaldo: historial(fila(hace(1), "1390", "1440"), fila("2011-01-03", "3.95", "3.99")),
		blueRespaldo:    historial(fila("2011-01-03", "4", "4.05"), fila(hace(0), "1", "2"), fila(hace(1), "1470", "1490")),
		ipc:             indices(`["2026-09-01", 9500.1234], ["2026-10-01", 9700], ["2026-11-01", null]`),
	}
}

func cotizaciones(t *testing.T, base *dbtest.Base, tipo string) string {
	t.Helper()
	return base.Valor(t, `SELECT string_agg(fecha || ' ' || venta, ', ' ORDER BY fecha DESC) FROM cotizaciones_dolar WHERE tipo = $1`, tipo)
}

func ipcGuardado(t *testing.T, base *dbtest.Base) string {
	t.Helper()
	return base.Valor(t, `SELECT string_agg(mes || ' ' || indice, ', ' ORDER BY mes) FROM ipc_mensual`)
}

const ipcCompleto = "2026-09-01 9500.1234, 2026-10-01 9700.0000"

func TestTodasLasFuentesBien(t *testing.T) {
	respuestas := todoBien()
	base, tarea := montar(t, respuestas)
	// Dos veces: la segunda no cambia nada, ni siquiera si la fuente ya da otra
	// cosa. Lo guardado no se corrige (ADR-0018).
	for vez := range 2 {
		if err := tarea.Correr(t.Context()); err != nil {
			t.Fatal(err)
		}
		if v, e := cotizaciones(t, base, "oficial"), hace(0)+" 1450.50, "+hace(1)+" 1440.00, 2011-01-03 3.99"; v != e {
			t.Errorf("vez %d, oficial: %s", vez, v)
		}
		// La de hoy es la de la fuente principal, no la del respaldo.
		if v, e := cotizaciones(t, base, "blue"), hace(0)+" 1500.00, "+hace(1)+" 1490.00, 2011-01-03 4.05"; v != e {
			t.Errorf("vez %d, blue: %s", vez, v)
		}
		if v := ipcGuardado(t, base); v != ipcCompleto {
			t.Errorf("vez %d, IPC: %s", vez, v)
		}
		respuestas[oficial] = ultima(hace(0), "1400", "1600")
	}
}

// Una fuente que falla no frena a las demás, pero la tarea avisa.
func TestFuentesConProblemas(t *testing.T) {
	deHoy := hace(0) + " 1450.50, "
	const viejas = "2011-01-03 3.99"
	conRespaldo := hace(1) + " 1440.00, " + viejas

	for nombre, c := range map[string]struct {
		cambios internet // "" es que está caída
		error   string   // lo que tiene que decir, "" si termina bien
		oficial string
		ipc     string
	}{
		"principal caída":          {internet{oficial: ""}, "503", conRespaldo, ipcCompleto},
		"respaldo caído":           {internet{oficialRespaldo: ""}, "respaldo", strings.TrimSuffix(deHoy, ", "), ipcCompleto},
		"IPC caído":                {internet{ipc: ""}, "IPC", deHoy + conRespaldo, ""},
		"responde otra cosa":       {internet{oficial: "<html>"}, "leer la respuesta", conRespaldo, ipcCompleto},
		"cotización en cero":       {internet{oficial: ultima(hace(0), "0", "0")}, "no es positiva", conRespaldo, ipcCompleto},
		"cotización negativa":      {internet{oficial: ultima(hace(0), "-5", "1450")}, "no es positiva", conRespaldo, ipcCompleto},
		"sin venta":                {internet{oficial: `{"compra": 1400, "fechaActualizacion": "` + hace(0) + `T12:00:00Z"}`}, "no es positiva", conRespaldo, ipcCompleto},
		"compra y venta al revés":  {internet{oficial: ultima(hace(0), "1500", "1400")}, "más caro", conRespaldo, ipcCompleto},
		"de mañana":                {internet{oficial: ultima(hace(-1), "1400", "1450")}, "no llegó", conRespaldo, ipcCompleto},
		"fuente abandonada":        {internet{oficial: ultima(hace(30), "1400", "1450")}, "no se actualiza", conRespaldo, ipcCompleto},
		"un domingo":               {internet{oficial: ultima(hace(2), "1400", "1430")}, "", hace(1) + " 1440.00, " + hace(2) + " 1430.00, " + viejas, ipcCompleto},
		"un día malo en el medio":  {internet{oficialRespaldo: historial(fila(hace(3), "1", "1420"), fila(hace(2), "1", "14.30"), fila(hace(1), "1", "1440"))}, "", deHoy + hace(1) + " 1440.00, " + hace(3) + " 1420.00", ipcCompleto},
		"historial sin nada bueno": {internet{oficialRespaldo: historial(fila(hace(1), "0", "0"))}, "ninguna cotización que sirva", strings.TrimSuffix(deHoy, ", "), ipcCompleto},
		"IPC con un salto":         {internet{ipc: indices(`["2026-09-01", 9500], ["2026-10-01", 97]`)}, "2026-10-01", deHoy + conRespaldo, ""},
		"IPC en cero":              {internet{ipc: indices(`["2026-09-01", 0]`)}, "2026-09-01", deHoy + conRespaldo, ""},
		"IPC de otro período":      {internet{ipc: indices(`["2026-09-15", 9500]`)}, "2026-09-15", deHoy + conRespaldo, ""},
		"IPC vacío":                {internet{ipc: indices(``)}, "vacía", deHoy + conRespaldo, ""},
		"IPC sin el valor":         {internet{ipc: indices(`["2026-09-01"]`)}, "IPC", deHoy + conRespaldo, ""},
	} {
		t.Run(nombre, func(t *testing.T) {
			respuestas := todoBien()
			maps.Copy(respuestas, c.cambios)
			maps.DeleteFunc(respuestas, func(_, cuerpo string) bool { return cuerpo == "" })
			base, tarea := montar(t, respuestas)

			err := tarea.Correr(t.Context())
			if (err == nil) != (c.error == "") || (err != nil && !strings.Contains(err.Error(), c.error)) {
				t.Errorf("error: %v; se esperaba %q", err, c.error)
			}
			if v := cotizaciones(t, base, "oficial"); v != c.oficial {
				t.Errorf("oficial: %s\nse esperaba %s", v, c.oficial)
			}
			// El blue no tiene la culpa de nada.
			if v := cotizaciones(t, base, "blue"); !strings.HasPrefix(v, hace(0)+" 1500.00") {
				t.Errorf("blue: %s", v)
			}
			if v := ipcGuardado(t, base); v != c.ipc {
				t.Errorf("IPC: %s", v)
			}
		})
	}
}

// Un punto corrido multiplica por 100 o por 1000, y lo verían todos los negocios.
func TestCotizacionMuyLejosDeLaGuardada(t *testing.T) {
	respuestas := todoBien()
	respuestas[oficial] = ultima(hace(0), "1.4", "1.450")
	delete(respuestas, oficialRespaldo)
	base, tarea := montar(t, respuestas)
	base.Ejecutar(t, `INSERT INTO cotizaciones_dolar (tipo, fecha, compra, venta) VALUES ('oficial', $1::text::date, 1390, 1440)`, hace(1))

	if err := tarea.Correr(t.Context()); err == nil || !strings.Contains(err.Error(), "muy lejos") {
		t.Errorf("error: %v", err)
	}
	if v := cotizaciones(t, base, "oficial"); v != hace(1)+" 1440.00" {
		t.Errorf("oficial: %s", v)
	}
}

// Con la semana completa, al respaldo no se lo molesta.
func TestSemanaCompleta(t *testing.T) {
	respuestas := todoBien()
	delete(respuestas, oficialRespaldo)
	base, tarea := montar(t, respuestas)
	base.Ejecutar(t, `INSERT INTO cotizaciones_dolar (tipo, fecha, compra, venta)
		SELECT 'oficial', $1::text::date - d, 1390, 1440 FROM generate_series(1, 6) d`, hace(0))
	if err := tarea.Correr(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestEventos(t *testing.T) {
	respuestas := todoBien()
	_, tarea := montar(t, respuestas)
	pedir := func(metodo string) int {
		w := httptest.NewRecorder()
		tarea.Eventos().ServeHTTP(w, httptest.NewRequest(metodo, "/events", strings.NewReader("{}")))
		return w.Code
	}
	if c := pedir(http.MethodPost); c != http.StatusOK {
		t.Errorf("con todo bien: %d", c)
	}
	delete(respuestas, ipc)
	if c := pedir(http.MethodPost); c != http.StatusInternalServerError {
		t.Errorf("con una fuente caída: %d, y sin un 500 nadie la reintenta", c)
	}
	if c := pedir(http.MethodGet); c != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", c)
	}
}

func TestSinBase(t *testing.T) {
	_, tarea := montar(t, todoBien())
	tarea.BaseDatosURL = "postgres://app_datos:secreta@127.0.0.1:1/grizz"
	if err := tarea.Correr(t.Context()); err == nil || strings.Contains(err.Error(), "secreta") {
		t.Errorf("sin base: %v", err)
	}
}
