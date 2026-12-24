package secretos

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ssmFalso responde como SSM: solo conoce un parámetro.
func ssmFalso(t *testing.T) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var pedido struct {
			Name           string
			WithDecryption bool
		}
		if err := json.NewDecoder(r.Body).Decode(&pedido); err != nil {
			t.Error(err)
		}
		if r.Header.Get("X-Amz-Target") != "AmazonSSM.GetParameter" || !pedido.WithDecryption {
			t.Errorf("se pidió %s, con descifrado = %v", r.Header.Get("X-Amz-Target"), pedido.WithDecryption)
		}
		if !strings.Contains(r.Header.Get("Authorization"), "Credential=clave-de-prueba/") {
			t.Errorf("sin firmar: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		if pedido.Name != "/grizz/prod/base" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"ParameterNotFound"}`))
			return
		}
		_, _ = w.Write([]byte(`{"Parameter":{"Name":"/grizz/prod/base","Value":"postgres://secreta"}}`))
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func entorno(extra map[string]string) func(string) string {
	base := map[string]string{"AWS_REGION": "sa-east-1", "AWS_ACCESS_KEY_ID": "clave-de-prueba", "AWS_SECRET_ACCESS_KEY": "x"}
	return func(n string) string {
		if v, ok := extra[n]; ok {
			return v
		}
		return base[n]
	}
}

func TestTraeLosQueEstanEnSSMYDejaElResto(t *testing.T) {
	leer, err := agregar(t.Context(), entorno(map[string]string{
		"BASE_DATOS_URL_SSM": "/grizz/prod/base",
		"PUERTO":             "9000",
	}), ssmFalso(t), []string{"BASE_DATOS_URL", "PUERTO"})
	if err != nil {
		t.Fatal(err)
	}
	if v := leer("BASE_DATOS_URL"); v != "postgres://secreta" {
		t.Errorf("BASE_DATOS_URL = %q", v)
	}
	if v := leer("PUERTO"); v != "9000" {
		t.Errorf("PUERTO = %q", v)
	}
}

func TestFallaDiciendoCualFalta(t *testing.T) {
	_, err := agregar(t.Context(), entorno(map[string]string{"BASE_DATOS_URL_SSM": "/grizz/prod/otra"}),
		ssmFalso(t), []string{"BASE_DATOS_URL"})
	if err == nil || !strings.Contains(err.Error(), "/grizz/prod/otra") {
		t.Errorf("error = %v, tiene que nombrar al parámetro", err)
	}
}

func TestFueraDeAWSNoSeConectaANadie(t *testing.T) {
	leer, err := agregar(t.Context(), entorno(nil), "http://127.0.0.1:1", []string{"BASE_DATOS_URL"})
	if err != nil {
		t.Fatal(err)
	}
	if v := leer("BASE_DATOS_URL"); v != "" {
		t.Errorf("BASE_DATOS_URL = %q", v)
	}
}
