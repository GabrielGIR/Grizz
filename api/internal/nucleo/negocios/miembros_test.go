package negocios_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func listarMiembros(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID) ([]contrato.Miembro, error) {
	r, err := m.ListarMiembros(ctx, contrato.ListarMiembrosRequestObject{Params: contrato.ListarMiembrosParams{XNegocioId: negocioID}})
	if err != nil {
		return nil, err
	}
	return r.(contrato.ListarMiembros200JSONResponse), nil
}

func darDeBajaMiembro(ctx context.Context, m *negocios.Manejador, negocioID, id uuid.UUID) (contrato.Miembro, error) {
	r, err := m.DarDeBajaMiembro(ctx, contrato.DarDeBajaMiembroRequestObject{Id: id, Params: contrato.DarDeBajaMiembroParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Miembro{}, err
	}
	return contrato.Miembro(r.(contrato.DarDeBajaMiembro200JSONResponse)), nil
}

func TestEquipo(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	ctx := como(t, n.Dueno)
	centro := n.CrearSucursal(t, "Centro")
	zoeID, zoe := n.CrearMiembro(t, "encargado", centro)
	anaID, ana := n.CrearMiembro(t, "empleado", centro)
	ponerNombre(t, base, zoeID, "Zoe")
	ponerNombre(t, base, anaID, "ana")
	ponerNombre(t, base, n.DuenoID, "Zulma")
	zoe.Nombre, ana.Nombre = "Zoe", "ana"

	// Que el dueño trabaje también en otro negocio no lo tiene que mezclar: RLS
	// deja ver las membresías propias de todos lados.
	otro := base.CrearNegocio(t)
	base.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por) VALUES ($1, $2, $3, 'empleado', $4, $5)`,
		dbtest.NuevoID(t), otro.ID, n.DuenoID, otro.CrearSucursal(t, "De otro"), otro.DuenoID)

	equipo, err := listarMiembros(ctx, m, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(equipo) != 3 || equipo[0].Usuario.Id != n.DuenoID || equipo[1].Usuario.Id != anaID || equipo[2].Usuario.Id != zoeID {
		t.Fatalf("equipo = %+v", equipo)
	}
	if d := equipo[0]; d.Rol != contrato.RolDueno || d.SucursalId != nil {
		t.Errorf("el dueño = %+v", d)
	}
	if e := equipo[1]; e.Rol != contrato.RolEmpleado || *e.SucursalId != centro || e.Usuario.Email != ana.Email || e.Desde.IsZero() {
		t.Errorf("ana = %+v", e)
	}

	_, err = darDeBajaMiembro(ctx, m, n.ID, equipo[0].Id)
	esperar(t, err, 409, "baja_del_dueno")
	_, err = darDeBajaMiembro(ctx, m, n.ID, membresiaDe(t, base, otro, otro.DuenoID))
	esperar(t, err, 404, "no_existe")
	_, err = darDeBajaMiembro(ctx, m, n.ID, anaID) // el del usuario, no el de la membresía
	esperar(t, err, 404, "no_existe")

	if _, err := verPermisos(como(t, ana), m, n.ID); err != nil {
		t.Fatalf("antes de la baja: %v", err)
	}
	cuando := `SELECT baja_en FROM membresias WHERE id = $1`
	fecha := ""
	for range 2 { // repetirlo devuelve lo mismo
		baja, err := darDeBajaMiembro(ctx, m, n.ID, equipo[1].Id)
		if err != nil || baja.Id != equipo[1].Id || baja.Usuario.Nombre != "ana" {
			t.Errorf("baja = %+v, %v", baja, err)
		}
		if got := base.Valor(t, cuando, equipo[1].Id); got == "" || (fecha != "" && got != fecha) {
			t.Errorf("baja_en = %q, después de %q", got, fecha)
		} else {
			fecha = got
		}
	}
	_, err = verPermisos(como(t, ana), m, n.ID)
	esperar(t, err, 403, "sin_acceso")
	if equipo, err = listarMiembros(ctx, m, n.ID); err != nil || len(equipo) != 2 {
		t.Errorf("después de la baja: %+v, %v", equipo, err)
	}
}
