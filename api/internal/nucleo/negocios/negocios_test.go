package negocios_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func crearNegocio(ctx context.Context, m *negocios.Manejador, nuevo contrato.NegocioNuevo) (contrato.Negocio, error) {
	r, err := m.CrearNegocio(ctx, contrato.CrearNegocioRequestObject{Body: &nuevo})
	if err != nil {
		return contrato.Negocio{}, err
	}
	return contrato.Negocio(r.(contrato.CrearNegocio201JSONResponse)), nil
}

func nuevoNegocio(nombre string) contrato.NegocioNuevo {
	return contrato.NegocioNuevo{Nombre: nombre, CondicionIva: contrato.Monotributo}
}

func TestCrearNegocio(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	// Alguien que nunca entró: su usuario se crea en el mismo pedido.
	quien := auth.Identidad{Sub: "test|" + uuid.NewString(), Email: uuid.NewString() + "@ejemplo.com", Nombre: "Ana"}

	n, err := crearNegocio(como(t, quien), m, nuevoNegocio("  Motos Ana "))
	if err != nil {
		t.Fatal(err)
	}
	if n.Nombre != "Motos Ana" || n.ZonaHoraria != "America/Argentina/Buenos_Aires" || n.CondicionIva != contrato.Monotributo {
		t.Errorf("negocio = %+v", n)
	}
	zona, err := time.LoadLocation(n.ZonaHoraria)
	if err != nil {
		t.Fatal(err)
	}
	p, err := verPermisos(como(t, quien), m, n.Id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Rol != contrato.RolDueno || p.Estado != contrato.EnPrueba || !p.PruebaHasta.Equal(planes.FinDePrueba(n.CreadoEn, zona)) {
		t.Errorf("permisos = %+v", p)
	}
	sucursales, err := listarSucursales(como(t, quien), m, n.Id, true)
	if err != nil || len(sucursales) != 1 || sucursales[0].Nombre != "Principal" || sucursales[0].Numero != 1 {
		t.Errorf("sucursales = %+v, %v", sucursales, err)
	}
	if got := base.Valor(t, `SELECT string_agg(tipo || ultimo, ' ' ORDER BY tipo) FROM contadores WHERE negocio_id = $1`, n.Id); got != "compra0 devolucion0 venta0" {
		t.Errorf("contadores = %q", got)
	}
	if got := base.Valor(t, `SELECT string_agg(nombre, ',' ORDER BY id) FROM gasto_categorias WHERE negocio_id = $1`, n.Id); got != "Alquiler,Sueldos,Servicios,Impuestos,Comisiones,Envíos,Publicidad,Mantenimiento,Otros" {
		t.Errorf("categorías de gasto = %q", got)
	}
}

func TestCrearNegocioControla(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	_, quien := base.CrearUsuario(t)

	for zona, esperado := range map[string]string{
		"America/Argentina/Ushuaia": "", "UTC": "",
		"": "zona_horaria_invalida", "Local": "zona_horaria_invalida",
		"Buenos Aires": "zona_horaria_invalida", "../../etc/passwd": "zona_horaria_invalida",
	} {
		pedido := nuevoNegocio("Con zona")
		pedido.ZonaHoraria = &zona
		n, err := crearNegocio(como(t, quien), m, pedido)
		if codigo(err) != esperado || (err == nil && n.ZonaHoraria != zona) {
			t.Errorf("zona %q: %+v, %v", zona, n, err)
		}
	}

	// El espacio que no se corta pasa el contrato, que pide algo distinto de \s.
	_, err := crearNegocio(como(t, quien), m, nuevoNegocio("\u00a0"))
	esperar(t, err, 422, "sin_nombre")
	pedido := nuevoNegocio("Bien")
	pedido.Sucursal = new("\u00a0")
	_, err = crearNegocio(como(t, quien), m, pedido)
	esperar(t, err, 422, "sin_nombre")

	pedido.Sucursal = new(" Centro ")
	n, err := crearNegocio(como(t, quien), m, pedido)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := listarSucursales(como(t, quien), m, n.Id, false); err != nil || s[0].Nombre != "Centro" {
		t.Errorf("sucursales = %+v, %v", s, err)
	}
}

func TestLaPruebaEsUnaPorPersona(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)

	// Trabajar en el negocio de otro no gasta la prueba.
	ajeno := base.CrearNegocio(t)
	empleadoID, empleado := ajeno.CrearMiembro(t, "empleado", ajeno.CrearSucursal(t, "Centro"))
	estado := func(quien auth.Identidad) contrato.EstadoCuenta {
		t.Helper()
		n, err := crearNegocio(como(t, quien), m, nuevoNegocio("Uno más"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := verPermisos(como(t, quien), m, n.Id)
		if err != nil {
			t.Fatal(err)
		}
		return p.Estado
	}
	if got := estado(empleado); got != contrato.EnPrueba {
		t.Errorf("el primero: %s", got)
	}
	if got := estado(empleado); got != contrato.Vencida {
		t.Errorf("el segundo: %s", got)
	}
	// Haber dejado de ser dueño no devuelve la prueba.
	base.Ejecutar(t, `UPDATE membresias SET baja_en = now() WHERE usuario_id = $1 AND rol = 'dueno'`, empleadoID)
	if got := estado(empleado); got != contrato.Vencida {
		t.Errorf("el tercero, sin los otros: %s", got)
	}
}

// Con alguien que ya usaba Grizz: a quien entra por primera vez ya lo frena que
// las altas simultáneas quieran crear el mismo usuario.
func TestVariasAltasALaVezDanUnaSolaPrueba(t *testing.T) {
	base := dbtest.Nueva(t)
	id, quien := base.CrearUsuario(t)
	alta := func(m *negocios.Manejador) error {
		_, err := crearNegocio(como(t, quien), m, nuevoNegocio("A la vez"))
		return err
	}
	if r := aLaVez(t, base, alta, alta, alta, alta, alta); r[""] != 5 {
		t.Fatalf("resultados = %v", r)
	}
	if got := base.Valor(t, `SELECT count(*) FROM negocios WHERE creado_por = $1 AND prueba_hasta > creado_en`, id); got != "1" {
		t.Errorf("%s negocios con prueba", got)
	}
}

func TestCambiarNegocio(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	inscripto := contrato.ResponsableInscripto

	casos := []struct {
		nombre    string
		cambios   contrato.NegocioCambios
		esperado  string
		condicion contrato.CondicionIva
	}{
		{"nada", contrato.NegocioCambios{}, "Negocio de prueba", contrato.Monotributo},
		{"el nombre", contrato.NegocioCambios{Nombre: new(" Motos ")}, "Motos", contrato.Monotributo},
		{"el IVA", contrato.NegocioCambios{CondicionIva: &inscripto}, "Motos", inscripto},
	}
	for _, c := range casos {
		r, err := m.CambiarNegocio(como(t, n.Dueno), contrato.CambiarNegocioRequestObject{
			Params: contrato.CambiarNegocioParams{XNegocioId: n.ID}, Body: &c.cambios,
		})
		if err != nil {
			t.Fatalf("%s: %v", c.nombre, err)
		}
		if got := r.(contrato.CambiarNegocio200JSONResponse); got.Nombre != c.esperado || got.CondicionIva != c.condicion {
			t.Errorf("%s: %+v", c.nombre, got)
		}
	}
	_, err := m.CambiarNegocio(como(t, n.Dueno), contrato.CambiarNegocioRequestObject{
		Params: contrato.CambiarNegocioParams{XNegocioId: n.ID}, Body: &contrato.NegocioCambios{Nombre: new(strings.Repeat("\u2003", 3))},
	})
	esperar(t, err, 422, "sin_nombre")
}
