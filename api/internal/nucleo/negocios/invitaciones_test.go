package negocios_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func listarInvitaciones(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID) ([]contrato.Invitacion, error) {
	r, err := m.ListarInvitaciones(ctx, contrato.ListarInvitacionesRequestObject{Params: contrato.ListarInvitacionesParams{XNegocioId: negocioID}})
	if err != nil {
		return nil, err
	}
	return r.(contrato.ListarInvitaciones200JSONResponse), nil
}

func invitar(ctx context.Context, m *negocios.Manejador, negocioID uuid.UUID, rol contrato.RolInvitado, sucursalID uuid.UUID) (contrato.InvitacionCreada, error) {
	r, err := m.CrearInvitacion(ctx, contrato.CrearInvitacionRequestObject{
		Params: contrato.CrearInvitacionParams{XNegocioId: negocioID}, Body: &contrato.InvitacionNueva{Rol: rol, SucursalId: sucursalID},
	})
	if err != nil {
		return contrato.InvitacionCreada{}, err
	}
	return contrato.InvitacionCreada(r.(contrato.CrearInvitacion201JSONResponse)), nil
}

func revocarInvitacion(ctx context.Context, m *negocios.Manejador, negocioID, id uuid.UUID) (contrato.Invitacion, error) {
	r, err := m.RevocarInvitacion(ctx, contrato.RevocarInvitacionRequestObject{Id: id, Params: contrato.RevocarInvitacionParams{XNegocioId: negocioID}})
	if err != nil {
		return contrato.Invitacion{}, err
	}
	return contrato.Invitacion(r.(contrato.RevocarInvitacion200JSONResponse)), nil
}

func aceptarInvitacion(ctx context.Context, m *negocios.Manejador, codigo string) (contrato.Membresia, error) {
	r, err := m.AceptarInvitacion(ctx, contrato.AceptarInvitacionRequestObject{Body: &contrato.InvitacionCodigo{Codigo: codigo}})
	if err != nil {
		return contrato.Membresia{}, err
	}
	return contrato.Membresia(r.(contrato.AceptarInvitacion200JSONResponse)), nil
}

// mustInvitar crea una invitación de empleado que tiene que andar.
func mustInvitar(t *testing.T, m *negocios.Manejador, n dbtest.Negocio, sucursalID uuid.UUID) contrato.InvitacionCreada {
	t.Helper()
	i, err := invitar(como(t, n.Dueno), m, n.ID, contrato.RolInvitadoEmpleado, sucursalID)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestInvitarYAceptar(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")

	i, err := invitar(como(t, n.Dueno), m, n.ID, contrato.RolInvitadoEncargado, centro)
	if err != nil {
		t.Fatal(err)
	}
	if v := i.Invitacion; v.Rol != contrato.RolInvitadoEncargado || v.SucursalId != centro || v.VenceEn.Sub(v.CreadoEn) != 7*24*time.Hour {
		t.Errorf("invitación = %+v", v)
	}
	// La base guarda el hash y nada que permita armar el link.
	negocio, texto, _ := strings.Cut(i.Codigo, ".")
	token, err := base64.RawURLEncoding.DecodeString(texto)
	if err != nil || len(token) != 32 || negocio != n.ID.String() {
		t.Fatalf("código = %q", i.Codigo)
	}
	hash := sha256.Sum256(token)
	if got := base.Valor(t, `SELECT encode(token_hash, 'hex') FROM invitaciones WHERE id = $1`, i.Invitacion.Id); got != hex.EncodeToString(hash[:]) {
		t.Errorf("hash guardado = %s", got)
	}
	if pendientes, err := listarInvitaciones(como(t, n.Dueno), m, n.ID); err != nil || len(pendientes) != 1 || pendientes[0] != i.Invitacion {
		t.Errorf("pendientes = %+v, %v", pendientes, err)
	}

	// Alguien que nunca había entrado a Grizz.
	quien := auth.Identidad{Sub: "test|" + uuid.NewString(), Email: uuid.NewString() + "@ejemplo.com", Nombre: "Ana"}
	membresia, err := aceptarInvitacion(como(t, quien), m, " "+i.Codigo+"\n") // como se pega desde un chat
	if err != nil {
		t.Fatal(err)
	}
	if membresia.Negocio != (contrato.NegocioPropio{Id: n.ID, Nombre: "Negocio de prueba", ZonaHoraria: "America/Argentina/Buenos_Aires"}) ||
		membresia.Rol != contrato.RolEncargado || *membresia.SucursalId != centro {
		t.Errorf("membresía = %+v", membresia)
	}
	if p, err := verPermisos(como(t, quien), m, n.ID); err != nil || p.Rol != contrato.RolEncargado || *p.SucursalId != centro {
		t.Errorf("sus permisos = %+v, %v", p, err)
	}
	if pendientes, err := listarInvitaciones(como(t, n.Dueno), m, n.ID); err != nil || pendientes == nil || len(pendientes) != 0 {
		t.Errorf("después de usarla: %#v, %v", pendientes, err)
	}
}

func TestInvitarControlaLaSucursal(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	archivada := n.CrearSucursal(t, "Centro")
	base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, archivada)

	_, err := invitar(como(t, n.Dueno), m, n.ID, contrato.RolInvitadoEmpleado, archivada)
	esperar(t, err, 409, "sucursal_archivada")
	_, err = invitar(como(t, n.Dueno), m, n.ID, contrato.RolInvitadoEmpleado, base.CrearNegocio(t).CrearSucursal(t, "Ajena"))
	esperar(t, err, 404, "no_existe")
}

func TestAceptarUnCodigoQueNoSirve(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	bueno := mustInvitar(t, m, n, centro).Codigo
	_, token, _ := strings.Cut(bueno, ".")
	otroToken := base64.RawURLEncoding.EncodeToString(make([]byte, 32))

	usada, revocada, vencida := mustInvitar(t, m, n, centro), mustInvitar(t, m, n, centro), mustInvitar(t, m, n, centro)
	_, otra := base.CrearUsuario(t)
	if _, err := aceptarInvitacion(como(t, otra), m, usada.Codigo); err != nil {
		t.Fatal(err)
	}
	if _, err := revocarInvitacion(como(t, n.Dueno), m, n.ID, revocada.Invitacion.Id); err != nil {
		t.Fatal(err)
	}
	base.Ejecutar(t, `UPDATE invitaciones SET vence_en = now() WHERE id = $1`, vencida.Invitacion.Id)

	_, quien := base.CrearUsuario(t)
	casos := []struct {
		nombre, codigo string
		estado         int
		esperado       string
	}{
		{"vacío", " ", 404, "invitacion_inexistente"},
		{"solo el negocio", n.ID.String(), 404, "invitacion_inexistente"},
		{"solo el token", token, 404, "invitacion_inexistente"},
		{"cortado", bueno[:len(bueno)-3], 404, "invitacion_inexistente"},
		{"con algo de más", bueno + ".x", 404, "invitacion_inexistente"},
		{"otro token", n.ID.String() + "." + otroToken, 404, "invitacion_inexistente"},
		{"de otro negocio", base.CrearNegocio(t).ID.String() + "." + token, 404, "invitacion_inexistente"},
		{"un negocio que no existe", uuid.NewString() + "." + token, 404, "invitacion_inexistente"},
		{"usada", usada.Codigo, 410, "invitacion_usada"},
		{"revocada", revocada.Codigo, 410, "invitacion_revocada"},
		{"vencida", vencida.Codigo, 410, "invitacion_vencida"},
		{"el bueno, después de todo eso", bueno, 0, ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			_, err := aceptarInvitacion(como(t, quien), m, c.codigo)
			if c.esperado != "" {
				esperar(t, err, c.estado, c.esperado)
			} else if err != nil {
				t.Error(err)
			}
		})
	}
}

func TestAceptarSiYaTrabajaAhi(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	_, empleado := n.CrearMiembro(t, "empleado", centro)
	i := mustInvitar(t, m, n, centro)

	for _, quien := range []auth.Identidad{n.Dueno, empleado} {
		_, err := aceptarInvitacion(como(t, quien), m, i.Codigo)
		esperar(t, err, 409, "ya_es_miembro")
	}
	// No la gastaron. Y a quien la use, tocar el link otra vez le dice que ya entró.
	_, nuevo := base.CrearUsuario(t)
	if _, err := aceptarInvitacion(como(t, nuevo), m, i.Codigo); err != nil {
		t.Fatal(err)
	}
	_, err := aceptarInvitacion(como(t, nuevo), m, i.Codigo)
	esperar(t, err, 409, "ya_es_miembro")
}

func TestAceptarEnSoloLectura(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	i := mustInvitar(t, m, n, n.CrearSucursal(t, "Centro"))
	_, quien := base.CrearUsuario(t)

	if _, err := pedirBaja(como(t, n.Dueno), m, n.ID); err != nil {
		t.Fatal(err)
	}
	_, err := aceptarInvitacion(como(t, quien), m, i.Codigo)
	esperar(t, err, 402, "solo_lectura")
	if _, err := cancelarBaja(como(t, n.Dueno), m, n.ID); err != nil {
		t.Fatal(err)
	}
	n.Vencer(t, 1)
	_, err = aceptarInvitacion(como(t, quien), m, i.Codigo)
	esperar(t, err, 402, "solo_lectura")

	// La invitación sigue sirviendo cuando la cuenta se pone al día.
	n.Contratar(t, "basico", 1)
	if _, err := aceptarInvitacion(como(t, quien), m, i.Codigo); err != nil {
		t.Error(err)
	}
}

// RN-26: un Básico es el dueño y 2 personas más.
func TestAceptarConElEquipoCompleto(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	n.Contratar(t, "basico", 1)
	centro := n.CrearSucursal(t, "Centro")
	anaID, _ := n.CrearMiembro(t, "encargado", centro)

	// El segundo trabaja además en otros dos negocios: esas membresías, que RLS
	// le deja ver, no cuentan para este (ADR-0023).
	betoID, beto := base.CrearUsuario(t)
	for range 2 {
		otro := base.CrearNegocio(t)
		base.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por) VALUES ($1, $2, $3, 'empleado', $4, $5)`,
			dbtest.NuevoID(t), otro.ID, betoID, otro.CrearSucursal(t, "De otro"), otro.DuenoID)
	}
	if _, err := aceptarInvitacion(como(t, beto), m, mustInvitar(t, m, n, centro).Codigo); err != nil {
		t.Fatalf("el segundo: %v", err)
	}

	_, ceci := base.CrearUsuario(t)
	i := mustInvitar(t, m, n, centro) // invitar se puede: el límite se mira al aceptar
	_, err := aceptarInvitacion(como(t, ceci), m, i.Codigo)
	esperar(t, err, 402, "limite_usuarios")

	if _, err := darDeBajaMiembro(como(t, n.Dueno), m, n.ID, membresiaDe(t, base, n, anaID)); err != nil {
		t.Fatal(err)
	}
	if _, err := aceptarInvitacion(como(t, ceci), m, i.Codigo); err != nil {
		t.Errorf("con un lugar libre: %v", err)
	}
}

func TestVolverDespuesDeUnaBaja(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro, norte := n.CrearSucursal(t, "Centro"), n.CrearSucursal(t, "Norte")
	anaID, ana := n.CrearMiembro(t, "encargado", centro)
	if _, err := darDeBajaMiembro(como(t, n.Dueno), m, n.ID, membresiaDe(t, base, n, anaID)); err != nil {
		t.Fatal(err)
	}
	membresia, err := aceptarInvitacion(como(t, ana), m, mustInvitar(t, m, n, norte).Codigo)
	if err != nil || membresia.Rol != contrato.RolEmpleado || *membresia.SucursalId != norte {
		t.Errorf("%+v, %v", membresia, err)
	}
	if got := base.Valor(t, `SELECT string_agg(rol || (baja_en IS NULL), ' ' ORDER BY id) FROM membresias WHERE negocio_id = $1 AND usuario_id = $2`, n.ID, anaID); got != "encargadofalse empleadotrue" {
		t.Errorf("membresías = %q", got)
	}
}

func TestRevocarInvitacion(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	i := mustInvitar(t, m, n, centro)

	cuando := `SELECT revocada_en FROM invitaciones WHERE id = $1`
	if r, err := revocarInvitacion(como(t, n.Dueno), m, n.ID, i.Invitacion.Id); err != nil || r != i.Invitacion {
		t.Errorf("%+v, %v", r, err)
	}
	antes := base.Valor(t, cuando, i.Invitacion.Id)
	if r, err := revocarInvitacion(como(t, n.Dueno), m, n.ID, i.Invitacion.Id); err != nil || r != i.Invitacion {
		t.Errorf("repetida: %+v, %v", r, err)
	}
	if got := base.Valor(t, cuando, i.Invitacion.Id); got != antes {
		t.Errorf("la fecha pasó de %s a %s", antes, got)
	}
	if pendientes, err := listarInvitaciones(como(t, n.Dueno), m, n.ID); err != nil || len(pendientes) != 0 {
		t.Errorf("pendientes = %+v, %v", pendientes, err)
	}

	usada := mustInvitar(t, m, n, centro)
	_, quien := base.CrearUsuario(t)
	if _, err := aceptarInvitacion(como(t, quien), m, usada.Codigo); err != nil {
		t.Fatal(err)
	}
	_, err := revocarInvitacion(como(t, n.Dueno), m, n.ID, usada.Invitacion.Id)
	esperar(t, err, 409, "invitacion_aceptada")

	otro := base.CrearNegocio(t)
	ajena := mustInvitar(t, m, otro, otro.CrearSucursal(t, "Ajena"))
	_, err = revocarInvitacion(como(t, n.Dueno), m, n.ID, ajena.Invitacion.Id)
	esperar(t, err, 404, "no_existe")
	if got := base.Valor(t, cuando, ajena.Invitacion.Id); got != "" {
		t.Error("revocó la de otro negocio")
	}
}

func TestAceptarALaVez(t *testing.T) {
	base := dbtest.Nueva(t)
	m := preparar(t, base)
	aceptar := func(codigo string) func(*negocios.Manejador) error {
		_, quien := base.CrearUsuario(t)
		return func(m *negocios.Manejador) error {
			_, err := aceptarInvitacion(como(t, quien), m, codigo)
			return err
		}
	}

	t.Run("el mismo link", func(t *testing.T) {
		n := base.CrearNegocio(t)
		i := mustInvitar(t, m, n, n.CrearSucursal(t, "Centro"))
		r := aLaVez(t, base, aceptar(i.Codigo), aceptar(i.Codigo), aceptar(i.Codigo), aceptar(i.Codigo))
		if r[""] != 1 || r["invitacion_usada"] != 3 {
			t.Errorf("resultados = %v", r)
		}
	})
	t.Run("el último lugar", func(t *testing.T) {
		n := base.CrearNegocio(t)
		n.Contratar(t, "basico", 1)
		centro := n.CrearSucursal(t, "Centro")
		n.CrearMiembro(t, "empleado", centro)
		var personas []func(*negocios.Manejador) error
		for range 4 {
			personas = append(personas, aceptar(mustInvitar(t, m, n, centro).Codigo))
		}
		if r := aLaVez(t, base, personas...); r[""] != 1 || r["limite_usuarios"] != 3 {
			t.Errorf("resultados = %v", r)
		}
	})
	t.Run("mientras se revoca", func(t *testing.T) {
		n := base.CrearNegocio(t)
		i := mustInvitar(t, m, n, n.CrearSucursal(t, "Centro"))
		r := aLaVez(t, base, aceptar(i.Codigo), func(m *negocios.Manejador) error {
			_, err := revocarInvitacion(como(t, n.Dueno), m, n.ID, i.Invitacion.Id)
			return err
		})
		if r[""] != 1 || r["invitacion_revocada"]+r["invitacion_aceptada"] != 1 {
			t.Errorf("resultados = %v", r)
		}
	})
	t.Run("mientras se archiva la sucursal", func(t *testing.T) {
		n := base.CrearNegocio(t)
		n.CrearSucursal(t, "Centro")
		norte := n.CrearSucursal(t, "Norte")
		i := mustInvitar(t, m, n, norte)
		r := aLaVez(t, base, aceptar(i.Codigo), func(m *negocios.Manejador) error {
			_, err := archivarSucursal(como(t, n.Dueno), m, n.ID, norte)
			return err
		})
		if r[""] != 1 || r["invitacion_revocada"]+r["sucursal_con_miembros"] != 1 {
			t.Errorf("resultados = %v", r)
		}
	})
}
