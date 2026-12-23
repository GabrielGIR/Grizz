package negocios_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func listarSucursales(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID, archivadas bool) ([]contrato.Sucursal, error) {
	r, err := m.ListarSucursales(ctx, contrato.ListarSucursalesRequestObject{
		Params: contrato.ListarSucursalesParams{XNegocioId: negocioID, Archivadas: &archivadas},
	})
	if err != nil {
		return nil, err
	}
	return r.(contrato.ListarSucursales200JSONResponse), nil
}

func crearSucursal(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID, nombre string, copiarDe *uuid.UUID) (contrato.Sucursal, error) {
	r, err := m.CrearSucursal(ctx, contrato.CrearSucursalRequestObject{
		Params: contrato.CrearSucursalParams{XNegocioId: negocioID}, Body: &contrato.SucursalNueva{Nombre: nombre, CopiarPreciosDe: copiarDe},
	})
	if err != nil {
		return contrato.Sucursal{}, err
	}
	return contrato.Sucursal(r.(contrato.CrearSucursal201JSONResponse)), nil
}

func renombrarSucursal(ctx context.Context, m *negocios.Manejador, negocioID, id uuid.UUID, nombre string) (contrato.Sucursal, error) {
	r, err := m.RenombrarSucursal(ctx, contrato.RenombrarSucursalRequestObject{
		Id: id, Params: contrato.RenombrarSucursalParams{XNegocioId: negocioID}, Body: &contrato.SucursalCambios{Nombre: nombre},
	})
	if err != nil {
		return contrato.Sucursal{}, err
	}
	return contrato.Sucursal(r.(contrato.RenombrarSucursal200JSONResponse)), nil
}

func archivarSucursal(ctx context.Context, m *negocios.Manejador, negocioID, id uuid.UUID) (contrato.Sucursal, error) {
	r, err := m.ArchivarSucursal(ctx, contrato.ArchivarSucursalRequestObject{Id: id, Params: contrato.ArchivarSucursalParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Sucursal{}, err
	}
	return contrato.Sucursal(r.(contrato.ArchivarSucursal200JSONResponse)), nil
}

func desarchivarSucursal(ctx context.Context, m *negocios.Manejador, negocioID, id uuid.UUID) (contrato.Sucursal, error) {
	r, err := m.DesarchivarSucursal(ctx, contrato.DesarchivarSucursalRequestObject{Id: id, Params: contrato.DesarchivarSucursalParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Sucursal{}, err
	}
	return contrato.Sucursal(r.(contrato.DesarchivarSucursal200JSONResponse)), nil
}

func TestListarSucursales(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro, norte, sur := n.CrearSucursal(t, "Centro"), n.CrearSucursal(t, "Norte"), n.CrearSucursal(t, "Sur")
	base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, norte)
	base.CrearNegocio(t).CrearSucursal(t, "De otro")
	_, encargado := n.CrearMiembro(t, "encargado", sur)
	_, empleado := n.CrearMiembro(t, "empleado", sur)

	casos := []struct {
		nombre     string
		ctx        context.Context
		archivadas bool
		esperadas  []uuid.UUID
	}{
		{"el dueño", como(t, n.Dueno), false, []uuid.UUID{centro, sur}},
		{"el dueño con archivadas", como(t, n.Dueno), true, []uuid.UUID{centro, norte, sur}},
		{"el encargado, para transferir", como(t, encargado), false, []uuid.UUID{centro, sur}},
		{"el empleado, solo la suya", como(t, empleado), false, []uuid.UUID{sur}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			sucursales, err := listarSucursales(c.ctx, m, n.ID, c.archivadas)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]uuid.UUID, 0, len(sucursales))
			for _, s := range sucursales {
				ids = append(ids, s.Id)
				if s.Archivada != (s.Id == norte) {
					t.Errorf("archivada = %v en %s", s.Archivada, s.Nombre)
				}
			}
			if !slices.Equal(ids, c.esperadas) {
				t.Errorf("sucursales = %+v", sucursales)
			}
		})
	}

	vacio := base.CrearNegocio(t)
	if s, err := listarSucursales(como(t, vacio.Dueno), m, vacio.ID, false); s == nil || len(s) != 0 || err != nil {
		t.Errorf("sin sucursales tiene que salir una lista vacía: %#v, %v", s, err)
	}
}

func TestCrearSucursal(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.Contratar(t, "pro", 3)
	ctx := como(t, n.Dueno)
	centro := n.CrearSucursal(t, "Centro")
	casco := n.CrearProducto(t, "Casco", "M", "L")
	n.PonerPrecio(t, centro, casco.Variantes[0], "82800.50")

	_, err := crearSucursal(ctx, m, n.ID, "Norte", new(base.CrearNegocio(t).CrearSucursal(t, "De otro")))
	esperar(t, err, 404, "no_existe")

	norte, err := crearSucursal(ctx, m, n.ID, " Norte ", &centro)
	if err != nil {
		t.Fatal(err)
	}
	if norte.Nombre != "Norte" || norte.Numero != 2 || norte.Archivada {
		t.Errorf("sucursal = %+v", norte)
	}
	if got := base.Valor(t, `SELECT string_agg(variante_id || ' ' || precio, ',') FROM precios WHERE sucursal_id = $1`, norte.Id); got != casco.Variantes[0].String()+" 82800.50" {
		t.Errorf("precios = %q", got)
	}
	if got := base.Valor(t, `SELECT count(*) FROM contadores WHERE sucursal_id = $1`, norte.Id); got != "3" {
		t.Errorf("%s contadores", got)
	}

	// Una archivada deja lugar, pero no su número: ya está en sus comprobantes.
	if _, err := crearSucursal(ctx, m, n.ID, "Sur", nil); err != nil {
		t.Fatal(err)
	}
	base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE negocio_id = $1 AND numero = 3`, n.ID)
	oeste, err := crearSucursal(ctx, m, n.ID, "Oeste", nil)
	if err != nil || oeste.Numero != 4 {
		t.Errorf("la que sigue: %+v, %v", oeste, err)
	}
	if got := base.Valor(t, `SELECT count(*) FROM precios WHERE sucursal_id = $1`, oeste.Id); got != "0" {
		t.Errorf("sin pedirlo, copió %s precios", got)
	}
}

// RN-33: cuántas entran en cada plan.
func TestLimiteDeSucursales(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	casos := []struct {
		plan                string
		contratadas, entran int
	}{{"basico", 3, 1}, {"pro", 1, 1}, {"pro", 3, 3}, {"avanzado", 2, 2}, {"", 1, 1}}
	for _, c := range casos {
		n := base.CrearNegocio(t)
		if c.plan != "" { // sin plan, está en la prueba
			n.Contratar(t, c.plan, c.contratadas)
		}
		for range c.entran {
			if _, err := crearSucursal(como(t, n.Dueno), m, n.ID, "Otra", nil); err != nil {
				t.Fatalf("%q con %d contratadas: %v", c.plan, c.contratadas, err)
			}
		}
		_, err := crearSucursal(como(t, n.Dueno), m, n.ID, "Una de más", nil)
		esperar(t, err, 402, "limite_sucursales")
	}
}

func TestVariasSucursalesALaVezNoPasanElTope(t *testing.T) {
	base := dbtest.Nueva(t)
	n := base.CrearNegocio(t)
	n.Contratar(t, "pro", 3)
	n.CrearSucursal(t, "Centro")
	crear := func(m *negocios.Manejador) error {
		_, err := crearSucursal(como(t, n.Dueno), m, n.ID, "A la vez", nil)
		return err
	}
	if r := aLaVez(t, base, crear, crear, crear, crear, crear); r[""] != 2 || r["limite_sucursales"] != 3 {
		t.Errorf("resultados = %v", r)
	}
	if got := base.Valor(t, `SELECT string_agg(numero::text, ',' ORDER BY numero) FROM sucursales WHERE negocio_id = $1`, n.ID); got != "1,2,3" {
		t.Errorf("números = %s", got)
	}
}

func TestRenombrarSucursal(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	if s, err := renombrarSucursal(como(t, n.Dueno), m, n.ID, centro, " Plaza "); err != nil || s.Nombre != "Plaza" || s.Id != centro {
		t.Errorf("%+v, %v", s, err)
	}
	ajena := base.CrearNegocio(t).CrearSucursal(t, "Ajena")
	_, err := renombrarSucursal(como(t, n.Dueno), m, n.ID, ajena, "Mía")
	esperar(t, err, 404, "no_existe")
	if got := base.Valor(t, `SELECT nombre FROM sucursales WHERE id = $1`, ajena); got != "Ajena" {
		t.Errorf("cambió la de otro negocio: %s", got)
	}
}

func TestArchivarYDesarchivarSucursal(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.Contratar(t, "pro", 2)
	ctx := como(t, n.Dueno)
	centro := n.CrearSucursal(t, "Centro")

	_, err := archivarSucursal(ctx, m, n.ID, base.CrearNegocio(t).CrearSucursal(t, "Ajena"))
	esperar(t, err, 404, "no_existe")
	_, err = archivarSucursal(ctx, m, n.ID, centro)
	esperar(t, err, 409, "ultima_sucursal")

	norte := n.CrearSucursal(t, "Norte")
	casco := n.CrearProducto(t, "Casco").Variantes[0]
	n.CargarStock(t, norte, casco, "1", "100")
	_, err = archivarSucursal(ctx, m, n.ID, norte)
	esperar(t, err, 409, "sucursal_con_stock")
	base.Ejecutar(t, `UPDATE stock SET cantidad = 0 WHERE sucursal_id = $1`, norte)

	anaID, _ := n.CrearMiembro(t, "encargado", norte)
	betoID, _ := n.CrearMiembro(t, "empleado", norte)
	ceciID, _ := n.CrearMiembro(t, "empleado", centro)
	ponerNombre(t, base, anaID, "Ana")
	ponerNombre(t, base, betoID, "Beto")
	ponerNombre(t, base, ceciID, "Ceci")
	_, err = archivarSucursal(ctx, m, n.ID, norte)
	if p := esperar(t, err, 409, "sucursal_con_miembros"); !slices.Equal(p.Lista, []string{"Ana", "Beto"}) {
		t.Errorf("lista = %v", p.Lista)
	}
	for _, id := range []uuid.UUID{anaID, betoID} {
		if _, err := darDeBajaMiembro(ctx, m, n.ID, membresiaDe(t, base, n, id)); err != nil {
			t.Fatal(err)
		}
	}

	enNorte, err := invitar(ctx, m, n.ID, contrato.RolInvitadoEmpleado, norte)
	if err != nil {
		t.Fatal(err)
	}
	enCentro, err := invitar(ctx, m, n.ID, contrato.RolInvitadoEmpleado, centro)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := archivarSucursal(ctx, m, n.ID, norte); err != nil || !s.Archivada || s.Id != norte {
		t.Fatalf("%+v, %v", s, err)
	}
	_, quien := base.CrearUsuario(t)
	_, err = aceptarInvitacion(como(t, quien), m, enNorte.Codigo)
	esperar(t, err, 410, "invitacion_revocada")
	if _, err := aceptarInvitacion(como(t, quien), m, enCentro.Codigo); err != nil {
		t.Errorf("la invitación a otra sucursal: %v", err)
	}

	// Repetirlo no cambia nada, ni siquiera la fecha.
	cuando := `SELECT archivado_en FROM sucursales WHERE id = $1`
	antes := base.Valor(t, cuando, norte)
	if s, err := archivarSucursal(ctx, m, n.ID, norte); err != nil || !s.Archivada {
		t.Errorf("repetido: %+v, %v", s, err)
	}
	if got := base.Valor(t, cuando, norte); got != antes {
		t.Errorf("la fecha pasó de %s a %s", antes, got)
	}

	if s, err := desarchivarSucursal(ctx, m, n.ID, norte); err != nil || s.Archivada {
		t.Errorf("desarchivar: %+v, %v", s, err)
	}
	if s, err := desarchivarSucursal(ctx, m, n.ID, norte); err != nil || s.Archivada {
		t.Errorf("desarchivar dos veces: %+v, %v", s, err)
	}
}

func TestDesarchivarSucursalRespetaElTope(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.CrearSucursal(t, "Centro")
	norte := n.CrearSucursal(t, "Norte")
	base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, norte)

	_, err := desarchivarSucursal(como(t, n.Dueno), m, n.ID, norte)
	esperar(t, err, 402, "limite_sucursales")
	_, err = desarchivarSucursal(como(t, n.Dueno), m, n.ID, dbtest.NuevoID(t))
	esperar(t, err, 404, "no_existe")

	n.Contratar(t, "pro", 2)
	if s, err := desarchivarSucursal(como(t, n.Dueno), m, n.ID, norte); err != nil || s.Archivada {
		t.Errorf("con lugar: %+v, %v", s, err)
	}
}

func TestNoSePuedenArchivarTodasALaVez(t *testing.T) {
	base := dbtest.Nueva(t)
	n := base.CrearNegocio(t)
	var archivar []func(*negocios.Manejador) error
	for range 4 {
		id := n.CrearSucursal(t, "Una")
		archivar = append(archivar, func(m *negocios.Manejador) error {
			_, err := archivarSucursal(como(t, n.Dueno), m, n.ID, id)
			return err
		})
	}
	if r := aLaVez(t, base, archivar...); r[""] != 3 || r["ultima_sucursal"] != 1 {
		t.Errorf("resultados = %v", r)
	}
}

// Una compra en curso tiene la sucursal tomada. Archivarla espera a que termine,
// ve el stock que entró y se rechaza. Y no se traban entre sí: la compra todavía
// tiene que apuntar al negocio, que ya está bloqueado por el archivado.
func TestArchivarEsperaLaCompraEnCurso(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.CrearSucursal(t, "Centro")
	norte := n.CrearSucursal(t, "Norte")
	casco := n.CrearProducto(t, "Casco").Variantes[0]
	ctx := como(t, n.Dueno)

	archivado := make(chan error, 1)
	err := preparar(t, base).Acceso.Escribir(ctx, n.ID, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.Operar(ctx, tx, norte); err != nil {
			return err
		}
		go func() {
			_, err := archivarSucursal(ctx, m, n.ID, norte)
			archivado <- err
		}()
		esperarBloqueo(t, base, "BloquearSucursales")
		_, err := tx.Exec(ctx, `INSERT INTO stock (negocio_id, sucursal_id, variante_id, cantidad, costo_promedio) VALUES ($1, $2, $3, 1, 100)`,
			n.ID, norte, casco)
		return err
	})
	if err != nil {
		t.Fatalf("la compra: %v", err)
	}
	esperar(t, <-archivado, 409, "sucursal_con_stock")
}

// esperarBloqueo espera a que esa consulta esté frenada por otra transacción. Se
// conecta como la API porque Postgres le muestra a cada rol solo lo suyo.
func esperarBloqueo(t *testing.T, base *dbtest.Base, consulta string) {
	t.Helper()
	for range 200 {
		var frenada bool
		err := base.API.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND query LIKE '%' || $1::text || '%')`, consulta).Scan(&frenada)
		if err != nil {
			t.Fatal(err)
		}
		if frenada {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("nadie se quedó esperando en " + consulta)
}
