package administracion_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// buzon junta los emails en lugar de mandarlos.
type buzon struct {
	mu       sync.Mutex
	recibido []administracion.Email
	rechaza  string // el destinatario que da error
}

func (b *buzon) enviar(_ context.Context, e administracion.Email) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e.Para == b.rechaza {
		return errors.New("554 casilla llena: " + e.Para) // un servidor de verdad nombra al destinatario
	}
	b.recibido = append(b.recibido, e)
	return nil
}

func TestAQuienSeAvisa(t *testing.T) {
	base := dbtest.Nueva(t)
	for _, c := range []struct {
		nombre  string
		dias    int
		preparo string
		avisa   bool
	}{
		{"149 días vencida", 149, "", false},
		{"150 días vencida", 150, "", true},
		{"200 días vencida", 200, "", true},
		{"ya se le avisó", 160, `aviso_borrado_en = '2026-06-10'`, false},
		{"pidió la baja: ya sabe que se borra", 160, `baja_solicitada_en = '2026-06-10'`, false},
		{"tiene un plan al día", 160, `plan = 'pro', plan_vence_en = '2026-12-31'`, false},
		{"el plan venció después que la prueba", 160, `plan = 'pro', plan_vence_en = '2026-03-01'`, false},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			n := vencido(t, base)
			if c.preparo != "" {
				base.Ejecutar(t, `UPDATE negocios SET `+c.preparo+` WHERE id = $1`, n.ID)
			}
			antes := columna(t, base, n.ID, "aviso_borrado_en")
			a, _ := nuevo(base, aLosDias(c.dias))
			var b buzon
			if err := a.Avisar(t.Context(), b.enviar, n.ID); err != nil {
				t.Fatal(err)
			}
			if avisa := len(b.recibido) == 1; avisa != c.avisa {
				t.Errorf("mandó %d emails", len(b.recibido))
			}
			if anotado := columna(t, base, n.ID, "aviso_borrado_en") != antes; anotado != c.avisa {
				t.Errorf("quedó anotado = %v, se esperaba %v", anotado, c.avisa)
			}
		})
	}
}

func TestElAvisoDiceCuandoSeBorra(t *testing.T) {
	base := dbtest.Nueva(t)
	for _, c := range []struct {
		dias  int
		borra string
	}{
		{150, "09/07/2026"}, // 180 días después de vencer
		{200, "28/08/2026"}, // salió tarde: 30 días después del aviso
	} {
		n := vencido(t, base)
		base.Ejecutar(t, `UPDATE negocios SET nombre = E'Ñandú\n y Cía' WHERE id = $1`, n.ID)
		a, _ := nuevo(base, aLosDias(c.dias))
		var b buzon
		if err := a.Avisar(t.Context(), b.enviar, n.ID); err != nil {
			t.Fatal(err)
		}
		e := b.recibido[0]
		if e.Para != n.Dueno.Email || e.Asunto != "El "+c.borra+" se borran los datos de Ñandú y Cía en Grizz" {
			t.Errorf("a los %d días: para %s, %q", c.dias, e.Para, e.Asunto)
		}
		if !strings.Contains(e.Cuerpo, "venció el 09/01/2026") || !strings.Contains(e.Cuerpo, "El "+c.borra+" vamos a borrar") {
			t.Errorf("a los %d días dice:\n%s", c.dias, e.Cuerpo)
		}
	}
}

func TestUnEnvioFallidoNoFrenaALosDemas(t *testing.T) {
	base := dbtest.Nueva(t)
	primero, falla, ultimo := vencido(t, base), vencido(t, base), vencido(t, base)
	a, salida := nuevo(base, aLosDias(150))
	b := buzon{rechaza: falla.Dueno.Email}
	todos := []uuid.UUID{primero.ID, falla.ID, ultimo.ID}

	err := a.Avisar(t.Context(), b.enviar, todos...)
	if err == nil || !strings.Contains(err.Error(), falla.ID.String()) || !strings.Contains(err.Error(), "casilla llena") {
		t.Errorf("error = %v: no dice cuál falló", err)
	}
	if err != nil && strings.Contains(err.Error(), falla.Dueno.Email) {
		t.Errorf("el error termina en un log y tiene el email del dueño: %v", err)
	}
	if len(b.recibido) != 2 {
		t.Errorf("mandó %d emails, se esperaban los otros 2", len(b.recibido))
	}
	if columna(t, base, falla.ID, "aviso_borrado_en") != "" {
		t.Error("el que falló quedó como avisado")
	}
	if !strings.Contains(lineaDe(salida, falla.ID), "no se pudo") || !strings.Contains(lineaDe(salida, ultimo.ID), "avisado") {
		t.Errorf("no dice qué pasó con cada uno:\n%s", salida)
	}

	// La semana siguiente sale solo el que faltaba.
	b.rechaza = ""
	if err := a.Avisar(t.Context(), b.enviar, todos...); err != nil || len(b.recibido) != 3 {
		t.Errorf("al repetir: %d emails en total, error = %v", len(b.recibido), err)
	}
}

func TestSinServidorSoloDiceAQuien(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	a, salida := nuevo(base, aLosDias(150))
	if err := a.Avisar(t.Context(), nil, n.ID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida.String(), "no se manda ningún email") || !strings.Contains(lineaDe(salida, n.ID), "le toca") {
		t.Errorf("dijo:\n%s", salida)
	}
	if columna(t, base, n.ID, "aviso_borrado_en") != "" {
		t.Error("quedó como avisado")
	}
}

// Dos avisar a la vez, por ejemplo el programado y uno a mano: un solo email.
func TestAvisarDosVecesALaVez(t *testing.T) {
	base := dbtest.Nueva(t)
	n := vencido(t, base)
	var b buzon
	lento := func(ctx context.Context, e administracion.Email) error {
		time.Sleep(50 * time.Millisecond)
		return b.enviar(ctx, e)
	}
	var espera sync.WaitGroup
	for range 4 {
		espera.Go(func() {
			a, _ := nuevo(base, aLosDias(150))
			if err := a.Avisar(t.Context(), lento, n.ID); err != nil {
				t.Error(err)
			}
		})
	}
	espera.Wait()
	if len(b.recibido) != 1 {
		t.Errorf("recibió %d emails", len(b.recibido))
	}
}
