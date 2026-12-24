package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/peticion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// atender manda un request a h, con el ID "id-1", y devuelve la respuesta y lo
// que quedó en el log.
func atender(t *testing.T, h http.Handler, cuerpo string) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()
	var salida bytes.Buffer
	anterior := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&salida, nil)))
	defer slog.SetDefault(anterior)

	r := httptest.NewRequest(http.MethodPost, "/v1/ventas/123?token=secreto", strings.NewReader(cuerpo))
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, r.WithContext(peticion.ConID(r.Context(), "id-1")))

	var lineas []map[string]any
	for d := json.NewDecoder(&salida); ; {
		var linea map[string]any
		if err := d.Decode(&linea); errors.Is(err, io.EOF) {
			return resp, lineas
		} else if err != nil {
			t.Fatal(err)
		}
		lineas = append(lineas, linea)
	}
}

func leerProblema(t *testing.T, resp *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if tipo := resp.Header().Get("Content-Type"); tipo != "application/problem+json" {
		t.Errorf("Content-Type = %q", tipo)
	}
	var p map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &p); err != nil {
		t.Fatalf("el cuerpo no es JSON: %q", resp.Body)
	}
	return p
}

func TestEncadenarRespetaElOrden(t *testing.T) {
	var orden []string
	anotar := func(nombre string) Middleware {
		return func(siguiente http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				orden = append(orden, nombre)
				siguiente.ServeHTTP(w, r)
			})
		}
	}
	fin := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { orden = append(orden, "handler") })
	atender(t, Encadenar(fin, anotar("primero"), anotar("segundo")), "")
	if got := strings.Join(orden, " "); got != "primero segundo handler" {
		t.Errorf("orden = %q", got)
	}
}

func TestRegistrar(t *testing.T) {
	h := Registrar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticion.Anotar(r.Context(), "negocio_id", "n-1")
		peticion.Anotar(r.Context(), "negocio_id", "n-1") // otra transacción del mismo request
		w.WriteHeader(http.StatusCreated)
	}))
	_, log := atender(t, h, "cuerpo privado")

	if len(log) != 1 {
		t.Fatalf("se escribieron %d líneas, se esperaba 1", len(log))
	}
	for campo, esperado := range map[string]any{
		"request_id": "id-1", "metodo": "POST", "estado": 201.0, "negocio_id": "n-1",
	} {
		if log[0][campo] != esperado {
			t.Errorf("%s = %v, se esperaba %v", campo, log[0][campo], esperado)
		}
	}
	if linea, _ := json.Marshal(log[0]); strings.Contains(string(linea), "secreto") || strings.Contains(string(linea), "privado") {
		t.Errorf("el log tiene datos del request: %s", linea)
	}
}

func TestRecuperar(t *testing.T) {
	h := Registrar(Recuperar(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("dato interno")
	})))
	resp, log := atender(t, h, "")

	if resp.Code != http.StatusInternalServerError {
		t.Errorf("estado = %d, se esperaba 500", resp.Code)
	}
	if strings.Contains(resp.Body.String(), "dato interno") {
		t.Errorf("la respuesta muestra el error interno: %s", resp.Body)
	}
	if len(log) != 2 || !strings.Contains(log[0]["error"].(string), "dato interno") || log[1]["estado"] != 500.0 {
		t.Errorf("log = %v, se esperaba el panic y después el request con 500", log)
	}
}

func TestRecuperarNoMezclaUnaRespuestaEmpezada(t *testing.T) {
	h := Registrar(Recuperar(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "a medias")
		panic("falla")
	})))
	defer func() {
		if causa, _ := recover().(error); !errors.Is(causa, http.ErrAbortHandler) {
			t.Errorf("panic = %v, se esperaba ErrAbortHandler, que corta la conexión", causa)
		}
	}()
	atender(t, h, "")
	t.Error("siguió como si nada")
}

func TestLimitarCuerpo(t *testing.T) {
	leer := LimitarCuerpo(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			EscribirError(w, r, err)
		}
	}))
	for nombre, c := range map[string]struct{ tamano, estado int }{
		"justo 1 MB":     {maxCuerpo, http.StatusOK},
		"un byte de más": {maxCuerpo + 1, http.StatusRequestEntityTooLarge},
	} {
		t.Run(nombre, func(t *testing.T) {
			resp, _ := atender(t, leer, strings.Repeat("a", c.tamano))
			if resp.Code != c.estado {
				t.Errorf("estado = %d, se esperaba %d", resp.Code, c.estado)
			}
		})
	}
}

func TestEscribirError(t *testing.T) {
	t.Run("un problema se muestra", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := problema.Nuevo(http.StatusConflict, "sin_stock", "no alcanza el stock")
			EscribirError(w, r, errors.Join(errors.New("contexto"), err)) // también si viene envuelto
		})
		resp, log := atender(t, h, "")
		p := leerProblema(t, resp)
		if resp.Code != http.StatusConflict || p["codigo"] != "sin_stock" || p["detail"] != "no alcanza el stock" || p["request_id"] != "id-1" {
			t.Errorf("respuesta %d: %v", resp.Code, p)
		}
		if len(log) != 0 {
			t.Errorf("un error esperable quedó en el log: %v", log)
		}
	})

	t.Run("uno interno va solo al log", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			EscribirError(w, r, errors.New("clave de la base incorrecta"))
		})
		resp, log := atender(t, h, "")
		if p := leerProblema(t, resp); resp.Code != 500 || p["codigo"] != "error_interno" || strings.Contains(resp.Body.String(), "clave") {
			t.Errorf("respuesta %d: %v", resp.Code, p)
		}
		if len(log) != 1 || log[0]["error"] != "clave de la base incorrecta" || log[0]["request_id"] != "id-1" {
			t.Errorf("log = %v", log)
		}
	})
}
