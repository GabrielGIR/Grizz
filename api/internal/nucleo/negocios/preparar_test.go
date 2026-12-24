package negocios_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// mercaderia hace de módulo de inventario: el núcleo no puede importar el de
// verdad (ADR-0001). Mira las mismas tablas.
type mercaderia struct{}

func (mercaderia) HayStock(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) (hay bool, err error) {
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM stock WHERE negocio_id = $1 AND sucursal_id = $2 AND cantidad > 0)`,
		negocioID, sucursalID).Scan(&hay)
	return hay, err
}

func (mercaderia) VolverAUsar(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE productos SET archivado_en = NULL WHERE negocio_id = $1 AND id IN (SELECT v.producto_id
		FROM variantes v JOIN stock s ON s.variante_id = v.id WHERE s.sucursal_id = $2 AND s.cantidad > 0)`, negocioID, sucursalID)
	return err
}

func (mercaderia) CopiarPrecios(ctx context.Context, tx pgx.Tx, negocioID, desde, hacia uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO precios (negocio_id, sucursal_id, variante_id, precio)
		SELECT negocio_id, $3, variante_id, precio FROM precios WHERE negocio_id = $1 AND sucursal_id = $2`, negocioID, desde, hacia)
	return err
}

// preparar abre un manejador con su propio pool: dos en paralelo no se esperan
// por una conexión, solo por los bloqueos de la base.
func preparar(t *testing.T, base *dbtest.Base) *negocios.Manejador {
	t.Helper()
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	return &negocios.Manejador{Acceso: &acceso.Guardia{BD: bd}, Inventario: mercaderia{}}
}

func como(t *testing.T, quien auth.Identidad) context.Context {
	return auth.ConIdentidad(t.Context(), quien)
}

// codigo es el del problema, "" si anduvo, o el texto si es un error interno.
func codigo(err error) string {
	var p *problema.Problema
	switch {
	case err == nil:
		return ""
	case errors.As(err, &p):
		return p.Codigo
	}
	return err.Error()
}

func esperar(t *testing.T, err error, estado int, cod string) *problema.Problema {
	t.Helper()
	var p *problema.Problema
	if !errors.As(err, &p) || p.Estado != estado || p.Codigo != cod {
		t.Fatalf("error = %v, se esperaba %d %s", err, estado, cod)
	}
	return p
}

// aLaVez corre fn en paralelo, cada una con su manejador, y cuenta cómo
// terminaron: "" son las que anduvieron.
func aLaVez(t *testing.T, base *dbtest.Base, fns ...func(m *negocios.Manejador) error) map[string]int {
	t.Helper()
	var (
		espera  sync.WaitGroup
		salida  = make(chan struct{})
		errores = make([]error, len(fns))
	)
	for i, fn := range fns {
		m := preparar(t, base)
		espera.Go(func() {
			<-salida
			errores[i] = fn(m)
		})
	}
	close(salida)
	espera.Wait()
	cuantos := map[string]int{}
	for _, err := range errores {
		cuantos[codigo(err)]++
	}
	return cuantos
}

func membresiaDe(t *testing.T, base *dbtest.Base, n dbtest.Negocio, usuarioID uuid.UUID) uuid.UUID {
	t.Helper()
	return uuid.MustParse(base.Valor(t, `SELECT id FROM membresias WHERE negocio_id = $1 AND usuario_id = $2 AND baja_en IS NULL`, n.ID, usuarioID))
}

func ponerNombre(t *testing.T, base *dbtest.Base, usuarioID uuid.UUID, nombre string) {
	t.Helper()
	base.Ejecutar(t, `UPDATE usuarios SET nombre = $2 WHERE id = $1`, usuarioID, nombre)
}

// Cada operación con quién la puede hacer y si anda con la cuenta vencida. Los
// casos de cada una están en su archivo.
func TestQuienPuede(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	soloDueno := []string{acceso.Dueno}
	todos := []string{acceso.Dueno, acceso.Encargado, acceso.Empleado}

	type datos struct{ negocio, sucursal, otra, miembro, invitacion uuid.UUID }
	operaciones := []struct {
		nombre  string
		roles   []string
		vencida bool // anda igual en solo lectura
		hacer   func(ctx context.Context, d datos) error
	}{
		{"verNegocio", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := m.VerNegocio(ctx, contrato.VerNegocioRequestObject{Params: contrato.VerNegocioParams{XNegocioId: d.negocio}})
			return err
		}},
		{"cambiarNegocio", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := m.CambiarNegocio(ctx, contrato.CambiarNegocioRequestObject{
				Params: contrato.CambiarNegocioParams{XNegocioId: d.negocio}, Body: &contrato.NegocioCambios{Nombre: new("Otro")},
			})
			return err
		}},
		{"listarSucursales", todos, true, func(ctx context.Context, d datos) error {
			_, err := listarSucursales(ctx, m, d.negocio, false)
			return err
		}},
		{"listarSucursales con archivadas", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := listarSucursales(ctx, m, d.negocio, true)
			return err
		}},
		{"crearSucursal", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := crearSucursal(ctx, m, d.negocio, "Nueva", nil)
			return err
		}},
		{"renombrarSucursal", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := renombrarSucursal(ctx, m, d.negocio, d.sucursal, "Otro nombre")
			return err
		}},
		{"archivarSucursal", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := archivarSucursal(ctx, m, d.negocio, d.otra)
			return err
		}},
		{"desarchivarSucursal", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := desarchivarSucursal(ctx, m, d.negocio, d.otra)
			return err
		}},
		{"listarMiembros", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := listarMiembros(ctx, m, d.negocio)
			return err
		}},
		{"darDeBajaMiembro", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := darDeBajaMiembro(ctx, m, d.negocio, d.miembro)
			return err
		}},
		{"listarInvitaciones", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := listarInvitaciones(ctx, m, d.negocio)
			return err
		}},
		{"crearInvitacion", soloDueno, false, func(ctx context.Context, d datos) error {
			_, err := invitar(ctx, m, d.negocio, contrato.RolInvitadoEmpleado, d.sucursal)
			return err
		}},
		{"revocarInvitacion", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := revocarInvitacion(ctx, m, d.negocio, d.invitacion)
			return err
		}},
		{"verPermisos", todos, true, func(ctx context.Context, d datos) error {
			_, err := verPermisos(ctx, m, d.negocio)
			return err
		}},
		{"elegirPlan", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := elegirPlan(ctx, m, d.negocio, contrato.PlanEleccion{Plan: contrato.Pro, Sucursales: 2})
			return err
		}},
		{"pedirBaja", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := pedirBaja(ctx, m, d.negocio)
			return err
		}},
		{"cancelarBaja", soloDueno, true, func(ctx context.Context, d datos) error {
			_, err := cancelarBaja(ctx, m, d.negocio)
			return err
		}},
	}
	for _, o := range operaciones {
		t.Run(o.nombre, func(t *testing.T) {
			n := base.CrearNegocio(t)
			n.Contratar(t, "pro", 3)
			d := datos{negocio: n.ID, sucursal: n.CrearSucursal(t, "Centro"), otra: n.CrearSucursal(t, "Norte")}
			_, encargado := n.CrearMiembro(t, "encargado", d.sucursal)
			empleadoID, empleado := n.CrearMiembro(t, "empleado", d.sucursal)
			d.miembro = membresiaDe(t, base, n, empleadoID)
			invitacion, err := invitar(como(t, n.Dueno), m, n.ID, contrato.RolInvitadoEmpleado, d.sucursal)
			if err != nil {
				t.Fatal(err)
			}
			d.invitacion = invitacion.Invitacion.Id

			if got := codigo(o.hacer(como(t, base.CrearNegocio(t).Dueno), d)); got != "sin_acceso" {
				t.Errorf("el dueño de otro negocio: %q", got)
			}
			quienes := []struct {
				rol   string
				quien auth.Identidad
			}{{acceso.Encargado, encargado}, {acceso.Empleado, empleado}, {acceso.Dueno, n.Dueno}}
			for _, q := range quienes {
				esperado := ""
				if !slices.Contains(o.roles, q.rol) {
					esperado = "rol_no_permitido"
				}
				if got := codigo(o.hacer(como(t, q.quien), d)); got != esperado {
					t.Errorf("%s: %q, se esperaba %q", q.rol, got, esperado)
				}
			}

			base.Ejecutar(t, `UPDATE negocios SET baja_solicitada_en = NULL WHERE id = $1`, n.ID)
			n.Vencer(t, 1)
			esperado := "solo_lectura"
			if o.vencida {
				esperado = ""
			}
			if got := codigo(o.hacer(como(t, n.Dueno), d)); got != esperado {
				t.Errorf("con la cuenta vencida: %q, se esperaba %q", got, esperado)
			}
		})
	}
}
