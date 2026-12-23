package api_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/api"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/servidor"
)

// servidorPrueba es la API completa: los mismos middlewares, la misma validación
// y una base de verdad. Lo único que cambia es quién firma los tokens.
type servidorPrueba struct {
	base  *dbtest.Base
	h     http.Handler
	clave *rsa.PrivateKey
}

// Una clave para todos los tests: generarla tarda.
var claveDePrueba = sync.OnceValues(func() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, 2048) })

func montar(t *testing.T) servidorPrueba {
	t.Helper()
	base := dbtest.Nueva(t)
	return montarCon(t, base, base.URL)
}

func montarCon(t *testing.T, base *dbtest.Base, url string) servidorPrueba {
	t.Helper()
	bd, err := db.Abrir(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	clave, err := claveDePrueba()
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.Local(&clave.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := api.Nueva(bd, tokens)
	if err != nil {
		t.Fatal(err)
	}
	return servidorPrueba{base: base, h: servidor.Nuevo(0, v1, nil).Handler, clave: clave}
}

// sesion hace requests como una persona, en un negocio.
type sesion struct {
	servidorPrueba
	quien   auth.Identidad
	negocio uuid.UUID
}

func (s servidorPrueba) como(quien auth.Identidad, negocio uuid.UUID) sesion {
	return sesion{s, quien, negocio}
}

// mandar hace un request y devuelve el estado y el JSON de la respuesta. cuerpo
// puede ser nil.
func (s sesion) mandar(t *testing.T, metodo, ruta string, cuerpo any) (int, map[string]any) {
	t.Helper()
	resp := s.responder(t, metodo, ruta, cuerpo)
	var leido map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &leido); err != nil {
		t.Fatalf("%s %s: %d, y la respuesta no es un objeto JSON: %q", metodo, ruta, resp.Code, resp.Body)
	}
	return resp.Code, leido
}

func (s sesion) responder(t *testing.T, metodo, ruta string, cuerpo any) *httptest.ResponseRecorder {
	t.Helper()
	var texto []byte
	if cuerpo != nil {
		var err error
		if texto, err = json.Marshal(cuerpo); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(metodo, ruta, bytes.NewReader(texto))
	if cuerpo != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if s.negocio != uuid.Nil {
		r.Header.Set("X-Negocio-Id", s.negocio.String())
	}
	if s.quien.Sub != "" {
		token, err := auth.FirmarLocal(s.clave, s.quien, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp := httptest.NewRecorder()
	s.h.ServeHTTP(resp, r)
	return resp
}
