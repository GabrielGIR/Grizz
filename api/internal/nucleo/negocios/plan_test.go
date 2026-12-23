package negocios_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func verPermisos(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID) (contrato.Permisos, error) {
	r, err := m.VerPermisos(ctx, contrato.VerPermisosRequestObject{Params: contrato.VerPermisosParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Permisos{}, err
	}
	return contrato.Permisos(r.(contrato.VerPermisos200JSONResponse)), nil
}

func elegirPlan(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID, eleccion contrato.PlanEleccion) (contrato.Permisos, error) {
	r, err := m.ElegirPlan(ctx, contrato.ElegirPlanRequestObject{Params: contrato.ElegirPlanParams{XNegocioId: negocioID}, Body: &eleccion})
	if err != nil {
		return contrato.Permisos{}, err
	}
	return contrato.Permisos(r.(contrato.ElegirPlan200JSONResponse)), nil
}

func pedirBaja(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID) (contrato.Permisos, error) {
	r, err := m.PedirBaja(ctx, contrato.PedirBajaRequestObject{Params: contrato.PedirBajaParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Permisos{}, err
	}
	return contrato.Permisos(r.(contrato.PedirBaja200JSONResponse)), nil
}

func cancelarBaja(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID) (contrato.Permisos, error) {
	r, err := m.CancelarBaja(ctx, contrato.CancelarBajaRequestObject{Params: contrato.CancelarBajaParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Permisos{}, err
	}
	return contrato.Permisos(r.(contrato.CancelarBaja200JSONResponse)), nil
}

func TestVerPermisos(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	n.CrearMiembro(t, "encargado", centro)
	_, empleado := n.CrearMiembro(t, "empleado", centro)
	permisos := func() contrato.Permisos {
		t.Helper()
		p, err := verPermisos(como(t, n.Dueno), m, n.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	uno := contrato.Limites{Sucursales: 1, Usuarios: 2} // el dueño no cuenta

	p := permisos()
	if p.Rol != contrato.RolDueno || p.SucursalId != nil || p.Estado != contrato.EnPrueba || p.SoloLectura || p.Plan != nil ||
		*p.PlanEfectivo != contrato.Pro || p.PlanVenceEn != nil || p.SeBorraEn != nil || p.PlanElegido != nil ||
		p.Limites != (contrato.Limites{Sucursales: 1, Usuarios: 5}) || p.Uso != uno || !slices.Contains(p.Funciones, contrato.ActualizarPrecios) {
		t.Errorf("en la prueba: %+v", p)
	}
	if p, err := verPermisos(como(t, empleado), m, n.ID); err != nil || p.Rol != contrato.RolEmpleado || *p.SucursalId != centro || len(p.Funciones) != 5 {
		t.Errorf("el empleado: %+v, %v", p, err)
	}

	n.Vencer(t, 10)
	p = permisos()
	if p.Estado != contrato.Vencida || !p.SoloLectura || p.PlanEfectivo != nil || p.Funciones == nil || len(p.Funciones) != 0 ||
		p.SeBorraEn == nil || !p.SeBorraEn.Equal(p.PruebaHasta.AddDate(0, 0, 180)) {
		t.Errorf("vencida: %+v", p)
	}

	n.Contratar(t, "avanzado", 3)
	p = permisos()
	if p.Estado != contrato.Activa || *p.Plan != contrato.Avanzado || p.PlanVenceEn == nil || p.SeBorraEn != nil ||
		p.Limites != (contrato.Limites{Sucursales: 3, Usuarios: 0}) || p.Uso != uno {
		t.Errorf("con Avanzado: %+v", p)
	}
}

func TestPedirYCancelarLaBaja(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	ctx := como(t, n.Dueno)

	p, err := pedirBaja(ctx, m, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Estado != contrato.BajaPedida || !p.SoloLectura || p.SeBorraEn == nil || time.Until(*p.SeBorraEn).Round(24*time.Hour) != 30*24*time.Hour {
		t.Errorf("permisos = %+v", p)
	}
	if otra, err := pedirBaja(ctx, m, n.ID); err != nil || !otra.SeBorraEn.Equal(*p.SeBorraEn) {
		t.Errorf("pedirla de nuevo: %+v, %v", otra, err)
	}
	_, err = crearSucursal(ctx, m, n.ID, "Centro", nil)
	esperar(t, err, 402, "solo_lectura")
	_, err = elegirPlan(ctx, m, n.ID, contrato.PlanEleccion{Plan: contrato.Pro, Sucursales: 1})
	esperar(t, err, 409, "baja_pedida")

	for range 2 {
		if p, err := cancelarBaja(ctx, m, n.ID); err != nil || p.Estado != contrato.EnPrueba || p.SeBorraEn != nil {
			t.Errorf("cancelar: %+v, %v", p, err)
		}
	}
	if _, err = crearSucursal(ctx, m, n.ID, "Centro", nil); err != nil {
		t.Errorf("después de cancelar: %v", err)
	}
}

func TestElegirPlanControlaLasSucursales(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.CrearSucursal(t, "Centro")
	casos := []struct {
		plan       contrato.Plan
		sucursales int
		entra      bool
	}{
		{contrato.Basico, 1, true}, {contrato.Basico, 2, false},
		{contrato.Pro, 1, true}, {contrato.Pro, 4, true},
		{contrato.Avanzado, 1, false}, {contrato.Avanzado, 2, true}, {contrato.Avanzado, 5, true},
	}
	for _, c := range casos {
		p, err := elegirPlan(como(t, n.Dueno), m, n.ID, contrato.PlanEleccion{Plan: c.plan, Sucursales: c.sucursales})
		if !c.entra {
			esperar(t, err, 422, "sucursales_del_plan")
			continue
		}
		if err != nil || p.PlanElegido == nil || p.PlanElegido.Plan != c.plan || p.PlanElegido.Sucursales != c.sucursales {
			t.Errorf("%s con %d: %+v, %v", c.plan, c.sucursales, p.PlanElegido, err)
			continue
		}
		// Hasta que se registra el pago sigue rigiendo lo de antes.
		if p.Estado != contrato.EnPrueba || *p.PlanEfectivo != contrato.Pro || p.Limites.Sucursales != 1 {
			t.Errorf("%s con %d ya rige: %+v", c.plan, c.sucursales, p)
		}
	}
}

// El caso de ADR-0023: un Pro vencido con 2 sucursales y 3 personas pasa a Básico.
func TestBajarDePlanConLaCuentaVencida(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.Contratar(t, "pro", 2)
	ctx := como(t, n.Dueno)
	centro, norte := n.CrearSucursal(t, "Centro"), n.CrearSucursal(t, "Norte")
	casco := n.CrearProducto(t, "Casco").Variantes[0]
	n.CargarStock(t, norte, casco, "7", "5000")
	persona := func(nombre, rol string, sucursalID uuid.UUID) uuid.UUID {
		id, _ := n.CrearMiembro(t, rol, sucursalID)
		ponerNombre(t, base, id, nombre)
		return membresiaDe(t, base, n, id)
	}
	ana := persona("Ana", "encargado", centro)
	persona("Beto", "empleado", centro)
	ceci := persona("Ceci", "empleado", norte)
	invitacion := mustInvitar(t, m, n, norte)
	n.Vencer(t, 5)

	otro := base.CrearNegocio(t)
	ajena := otro.CrearSucursal(t, "Ajena")
	basico := func(archivar, bajas []uuid.UUID) contrato.PlanEleccion {
		return contrato.PlanEleccion{Plan: contrato.Basico, Sucursales: 1, ArchivarSucursales: &archivar, DarDeBaja: &bajas}
	}
	rechazos := []struct {
		nombre   string
		eleccion contrato.PlanEleccion
		estado   int
		codigo   string
		lista    []string
	}{
		{"sin sacar nada", basico(nil, nil), 409, "no_entra_en_el_plan", []string{
			"quedan 2 sucursales y elegiste 1: Centro, Norte", "quedan 3 usuarios y el plan permite 2: Ana, Beto, Ceci"}},
		{"sin marcar a quien trabaja en la que se archiva", basico([]uuid.UUID{norte}, []uuid.UUID{ana}), 409, "no_entra_en_el_plan", []string{
			"Ceci trabaja en una sucursal que se archiva: dale de baja también"}},
		{"sin dejar ninguna sucursal", basico([]uuid.UUID{norte, centro}, []uuid.UUID{ana, ceci}), 409, "no_entra_en_el_plan", []string{
			"Beto trabaja en una sucursal que se archiva: dale de baja también", "tiene que quedar al menos una sucursal abierta"}},
		{"la sucursal de otro negocio", basico([]uuid.UUID{norte, ajena}, []uuid.UUID{ceci}), 404, "no_existe", nil},
		{"el miembro de otro negocio", basico([]uuid.UUID{norte}, []uuid.UUID{ceci, membresiaDe(t, base, otro, otro.DuenoID)}), 404, "no_existe", nil},
		{"el dueño", basico([]uuid.UUID{norte}, []uuid.UUID{ceci, membresiaDe(t, base, n, n.DuenoID)}), 409, "baja_del_dueno", nil},
	}
	foto := func() string {
		return base.Valor(t, `SELECT concat(
			(SELECT string_agg(nombre || (archivado_en IS NULL), ' ' ORDER BY numero) FROM sucursales WHERE negocio_id = $1), ' / ',
			(SELECT count(*) FROM membresias WHERE negocio_id = $1 AND baja_en IS NULL), ' activos / ',
			(SELECT count(*) FROM invitaciones WHERE negocio_id = $1 AND revocada_en IS NULL), ' invitaciones / ',
			(SELECT concat(plan_elegido, sucursales_elegidas) FROM negocios WHERE id = $1))`, n.ID)
	}
	antes := foto()
	for _, c := range rechazos {
		t.Run(c.nombre, func(t *testing.T) {
			_, err := elegirPlan(ctx, m, n.ID, c.eleccion)
			if p := esperar(t, err, c.estado, c.codigo); !slices.Equal(p.Lista, c.lista) {
				t.Errorf("lista = %q", p.Lista)
			}
			if ahora := foto(); ahora != antes {
				t.Errorf("cambió algo: %s, y antes %s", ahora, antes)
			}
		})
	}

	// Los IDs repetidos no molestan.
	p, err := elegirPlan(ctx, m, n.ID, basico([]uuid.UUID{norte, norte}, []uuid.UUID{ceci, ceci}))
	if err != nil {
		t.Fatal(err)
	}
	if p.Uso != (contrato.Limites{Sucursales: 1, Usuarios: 2}) || p.Estado != contrato.Vencida || p.PlanElegido.Plan != contrato.Basico {
		t.Errorf("permisos = %+v", p)
	}
	if got := foto(); got != "Centrotrue Nortefalse / 3 activos / 0 invitaciones / basico1" {
		t.Errorf("quedó %s", got)
	}
	_, quien := base.CrearUsuario(t)
	_, err = aceptarInvitacion(como(t, quien), m, invitacion.Codigo)
	esperar(t, err, 410, "invitacion_revocada")

	// La sucursal conserva su stock, y vuelve con él (RN-08).
	n.Contratar(t, "pro", 2)
	if s, err := desarchivarSucursal(ctx, m, n.ID, norte); err != nil || s.Archivada {
		t.Errorf("desarchivar: %+v, %v", s, err)
	}
	if got := n.Stock(t, norte, casco); got != "7.000 a 5000.0000" {
		t.Errorf("stock = %s", got)
	}
}

// Pro admite 5 personas y Avanzado, las que sean.
func TestElegirPlanConMuchaGente(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.Contratar(t, "avanzado", 2)
	centro := n.CrearSucursal(t, "Centro")
	for range 6 {
		n.CrearMiembro(t, "empleado", centro)
	}
	_, err := elegirPlan(como(t, n.Dueno), m, n.ID, contrato.PlanEleccion{Plan: contrato.Pro, Sucursales: 1})
	esperar(t, err, 409, "no_entra_en_el_plan")
	if _, err := elegirPlan(como(t, n.Dueno), m, n.ID, contrato.PlanEleccion{Plan: contrato.Avanzado, Sucursales: 2}); err != nil {
		t.Error(err)
	}
}
