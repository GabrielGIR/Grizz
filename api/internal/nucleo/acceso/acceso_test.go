package acceso_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

func guardia(t *testing.T, base *dbtest.Base) *acceso.Guardia {
	t.Helper()
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	return &acceso.Guardia{BD: bd}
}

func TestSoloLectura(t *testing.T) {
	base := dbtest.Nueva(t)
	g := guardia(t, base)
	n := base.CrearNegocio(t)
	ctx := auth.ConIdentidad(t.Context(), n.Dueno)
	corrio := false
	fn := func(pgx.Tx, acceso.Actor) error { corrio = true; return nil }

	if err := g.Escribir(ctx, n.ID, fn); err != nil || !corrio {
		t.Fatalf("en la prueba: corrió = %v, error = %v", corrio, err)
	}
	n.Vencer(t, 1)
	corrio = false
	if err := g.Escribir(ctx, n.ID, fn); !errors.Is(err, acceso.ErrSoloLectura) || corrio {
		t.Errorf("escribir vencida: corrió = %v, error = %v", corrio, err)
	}
	if err := g.Leer(ctx, n.ID, fn); err != nil || !corrio {
		t.Errorf("leer vencida: corrió = %v, error = %v", corrio, err)
	}
}

func TestActor(t *testing.T) {
	centro, norte := uuid.New(), uuid.New()
	dueno := acceso.Actor{Membresia: db.Membresia{Rol: acceso.Dueno}}
	empleado := acceso.Actor{Membresia: db.Membresia{Rol: acceso.Empleado, SucursalID: &centro}}

	if err := dueno.ExigirSucursal(norte); err != nil {
		t.Errorf("el dueño en cualquier sucursal: %v", err)
	}
	if err := empleado.ExigirSucursal(centro); err != nil {
		t.Errorf("el empleado en la suya: %v", err)
	}
	if err := empleado.ExigirSucursal(norte); !errors.Is(err, acceso.ErrOtraSucursal) {
		t.Errorf("el empleado en otra: %v", err)
	}
	if f, err := dueno.FiltroSucursal(nil); f != nil || err != nil {
		t.Errorf("el dueño sin elegir: %v, %v", f, err)
	}
	if f, err := empleado.FiltroSucursal(nil); f == nil || *f != centro || err != nil {
		t.Errorf("el empleado sin elegir: %v, %v", f, err)
	}
	if err := empleado.ExigirRol(acceso.Encargado, acceso.Dueno); !errors.Is(err, acceso.ErrRol) {
		t.Errorf("rol: %v", err)
	}
	if err := dueno.ExigirFuncion(planes.ImportarCSV); !errors.Is(err, acceso.ErrFuncion) {
		t.Errorf("función sin plan: %v", err)
	}
}

// A las 23:30 del 31 de octubre en Argentina ya es noviembre en UTC.
func TestFechasEnLaZonaDelNegocio(t *testing.T) {
	zona := time.FixedZone("ART", -3*60*60)
	a := acceso.Actor{Zona: zona, Ahora: time.Date(2026, 11, 1, 2, 30, 0, 0, time.UTC)}

	if hoy := a.Hoy(); !hoy.Equal(time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("hoy es %s", hoy)
	}
	desde, hasta := a.LimitesDelMes(a.Ahora)
	if !desde.Equal(time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)) || !hasta.Equal(time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("el mes va de %s a %s", desde, hasta)
	}
}

// Usa los ajustes como ejemplo de documento, porque es la tabla más simple.
func TestCrearDocumento(t *testing.T) {
	base := dbtest.Nueva(t)
	g := guardia(t, base)
	n := base.CrearNegocio(t)
	sucursal := n.CrearSucursal(t, "Centro")
	producto := n.CrearProducto(t, "Casco")

	type pedido struct{ Detalle string }
	crear := func(n dbtest.Negocio, id uuid.UUID, p pedido) (string, bool, error) {
		return acceso.CrearDocumento(auth.ConIdentidad(t.Context(), n.Dueno), g, n.ID, id, p, acceso.Documento[string]{
			Hash: func(ctx context.Context, tx pgx.Tx) (h []byte, err error) {
				err = tx.QueryRow(ctx, `SELECT hash_pedido FROM ajustes WHERE id = $1`, id).Scan(&h)
				return h, err
			},
			Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
				r, err := tx.Exec(ctx, `INSERT INTO ajustes (id, negocio_id, sucursal_id, variante_id, cantidad, costo_unitario, motivo, detalle, hash_pedido, creado_por)
					VALUES ($1, $2, $3, $4, 1, 0, 'conteo', $5, $6, $7) ON CONFLICT (id) DO NOTHING`,
					id, a.NegocioID, sucursal, producto.Variantes[0], p.Detalle, hash, a.UsuarioID)
				if err == nil && r.RowsAffected() == 0 {
					return acceso.ErrRepetido
				}
				return err
			},
			Leer: func(ctx context.Context, tx pgx.Tx, _ acceso.Actor) (detalle string, err error) {
				err = tx.QueryRow(ctx, `SELECT detalle FROM ajustes WHERE id = $1`, id).Scan(&detalle)
				return detalle, err
			},
		})
	}

	id := dbtest.NuevoID(t)
	if doc, nuevo, err := crear(n, id, pedido{"hola"}); doc != "hola" || !nuevo || err != nil {
		t.Fatalf("el primero: %q, nuevo = %v, %v", doc, nuevo, err)
	}
	if doc, nuevo, err := crear(n, id, pedido{"hola"}); doc != "hola" || nuevo || err != nil {
		t.Errorf("el reintento: %q, nuevo = %v, %v", doc, nuevo, err)
	}
	codigo := func(err error) string {
		var p *problema.Problema
		errors.As(err, &p)
		if p == nil {
			return "ninguno"
		}
		return p.Codigo
	}
	if _, _, err := crear(n, id, pedido{"otra cosa"}); codigo(err) != "id_con_otro_contenido" {
		t.Errorf("mismo ID, otro contenido: %v", err)
	}
	if _, _, err := crear(n, uuid.New(), pedido{"v4"}); codigo(err) != "id_invalido" {
		t.Errorf("un UUID v4: %v", err)
	}
	// La base no deja ver que el ID es de otro negocio, pero tampoco lo repite.
	if _, _, err := crear(base.CrearNegocio(t), id, pedido{"hola"}); err == nil {
		t.Error("un ID de otro negocio se aceptó")
	}

	// Cinco pedidos iguales a la vez: uno crea, los demás reciben lo mismo.
	id = dbtest.NuevoID(t)
	var espera sync.WaitGroup
	nuevos := make(chan bool, 5)
	for range 5 {
		espera.Go(func() {
			doc, nuevo, err := crear(n, id, pedido{"a la vez"})
			if doc != "a la vez" || err != nil {
				t.Errorf("a la vez: %q, %v", doc, err)
			}
			nuevos <- nuevo
		})
	}
	espera.Wait()
	close(nuevos)
	creados := 0
	for nuevo := range nuevos {
		if nuevo {
			creados++
		}
	}
	if creados != 1 {
		t.Errorf("lo crearon %d pedidos", creados)
	}
}
