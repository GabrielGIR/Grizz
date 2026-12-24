// Package negocios atiende la cuenta: el negocio, sus sucursales, su equipo y su
// plan.
package negocios

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/ids"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// Inventario es lo que las sucursales le piden al módulo que maneja la
// mercadería. El núcleo no lo importa: main se lo pasa ya armado (ADR-0001).
type Inventario interface {
	// HayStock dice si queda mercadería en una sucursal.
	HayStock(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) (bool, error)
	// VolverAUsar desarchiva lo que tiene stock en una sucursal que se reabre.
	VolverAUsar(ctx context.Context, tx pgx.Tx, negocioID, sucursalID uuid.UUID) error
	// CopiarPrecios le pone a una sucursal nueva los precios de otra.
	CopiarPrecios(ctx context.Context, tx pgx.Tx, negocioID, desde, hacia uuid.UUID) error
}

// Manejador atiende las rutas de la cuenta y del plan.
type Manejador struct {
	Acceso     *acceso.Guardia
	Inventario Inventario
}

var (
	errZonaHoraria = problema.Nuevo(http.StatusUnprocessableEntity, "zona_horaria_invalida",
		"esa zona horaria no existe: elegí una como America/Argentina/Buenos_Aires")
	errSinNombre = problema.Nuevo(http.StatusUnprocessableEntity, "sin_nombre", "escribí un nombre")
)

// Con qué arranca un negocio si la persona no lo indica.
const (
	zonaInicial     = "America/Argentina/Buenos_Aires"
	sucursalInicial = "Principal"
)

// gastosIniciales son las categorías de gasto de un negocio nuevo (RN-20).
var gastosIniciales = []string{
	"Alquiler", "Sueldos", "Servicios", "Impuestos", "Comisiones", "Envíos", "Publicidad", "Mantenimiento", "Otros",
}

// CrearNegocio atiende POST /v1/negocios (CU-01).
func (m *Manejador) CrearNegocio(ctx context.Context, p contrato.CrearNegocioRequestObject) (contrato.CrearNegocioResponseObject, error) {
	quien, err := auth.DeContexto(ctx)
	if err != nil {
		return nil, err
	}
	nombre, err := limpiar(p.Body.Nombre)
	if err != nil {
		return nil, err
	}
	sucursal := sucursalInicial
	if p.Body.Sucursal != nil {
		if sucursal, err = limpiar(*p.Body.Sucursal); err != nil {
			return nil, err
		}
	}
	zona, err := leerZona(p.Body.ZonaHoraria)
	if err != nil {
		return nil, err
	}

	var negocio contrato.Negocio
	err = m.Acceso.BD.EnUsuario(ctx, quien, func(tx pgx.Tx, u db.Usuario) error {
		q := sqlcgen.New(tx)
		ahora, pruebaHasta, err := finDePrueba(ctx, q, u.ID, zona)
		if err != nil {
			return err
		}
		if p.Body.Id != nil {
			ya, err := q.YaCreoEste(ctx, sqlcgen.YaCreoEsteParams{UsuarioID: u.ID, NegocioID: *p.Body.Id})
			if err != nil {
				return fmt.Errorf("buscar el negocio: %w", err)
			}
			if ya {
				return yaCreado(ctx, tx, *p.Body.Id, nombre, &negocio)
			}
		}
		id, err := ids.Nuevo(p.Body.Id, ahora)
		if err != nil {
			return err
		}
		if err := db.ElegirNegocio(ctx, tx, id); err != nil {
			return err
		}
		err = q.CrearNegocio(ctx, sqlcgen.CrearNegocioParams{
			ID: id, Nombre: nombre, ZonaHoraria: zona.String(), CondicionIva: string(p.Body.CondicionIva),
			PruebaHasta: pruebaHasta, CreadoPor: u.ID,
		})
		if _, repetido := db.Repetido(err); repetido {
			return acceso.ErrRepetido
		}
		if err != nil {
			return fmt.Errorf("crear el negocio: %w", err)
		}
		if err := sumarMiembro(ctx, q, sqlcgen.CrearMembresiaParams{
			NegocioID: id, UsuarioID: u.ID, Rol: acceso.Dueno, CreadoPor: u.ID,
		}); err != nil {
			return err
		}
		suID, err := nuevoID()
		if err != nil {
			return err
		}
		if err := abrirSucursal(ctx, q, id, suID, u.ID, sucursal); err != nil {
			return err
		}
		if err := crearGastosIniciales(ctx, q, id, u.ID); err != nil {
			return err
		}
		negocio, err = verNegocio(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearNegocio201JSONResponse(negocio), nil
}

// yaCreado devuelve el negocio que esta persona creó con el mismo ID: es el pedido
// de antes, repetido porque no le llegó la respuesta.
func yaCreado(ctx context.Context, tx pgx.Tx, id uuid.UUID, nombre string, negocio *contrato.Negocio) (err error) {
	if err := db.ElegirNegocio(ctx, tx, id); err != nil {
		return err
	}
	if *negocio, err = verNegocio(ctx, sqlcgen.New(tx), id); err != nil {
		return err
	}
	if negocio.Nombre != nombre {
		return acceso.ErrOtroContenido
	}
	return nil
}

// finDePrueba calcula hasta cuándo dura la prueba de un negocio que se está
// creando. Es una por persona: a partir del segundo, ya nace terminada (RN-27).
//
// Bloquea al usuario: sus altas van de a una.
func finDePrueba(ctx context.Context, q *sqlcgen.Queries, usuarioID uuid.UUID, zona *time.Location) (ahora, fin time.Time, err error) {
	if ahora, err = q.BloquearUsuario(ctx, usuarioID); err != nil {
		return ahora, fin, fmt.Errorf("bloquear al usuario: %w", err)
	}
	otro, err := q.YaCreoOtro(ctx, usuarioID)
	if err != nil {
		return ahora, fin, fmt.Errorf("buscar otros negocios: %w", err)
	}
	if otro {
		return ahora, ahora, nil
	}
	return ahora, planes.FinDePrueba(ahora, zona), nil
}

func crearGastosIniciales(ctx context.Context, q *sqlcgen.Queries, negocioID, usuarioID uuid.UUID) error {
	ids := make([]uuid.UUID, len(gastosIniciales))
	for i := range ids {
		var err error
		if ids[i], err = nuevoID(); err != nil {
			return err
		}
	}
	err := q.CrearGastoCategorias(ctx, sqlcgen.CrearGastoCategoriasParams{
		Ids: ids, NegocioID: negocioID, Nombres: gastosIniciales, CreadoPor: usuarioID,
	})
	if err != nil {
		return fmt.Errorf("crear las categorías de gasto: %w", err)
	}
	return nil
}

// VerNegocio atiende GET /v1/negocio.
func (m *Manejador) VerNegocio(ctx context.Context, p contrato.VerNegocioRequestObject) (contrato.VerNegocioResponseObject, error) {
	var negocio contrato.Negocio
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) (err error) {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		negocio, err = verNegocio(ctx, sqlcgen.New(tx), a.NegocioID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.VerNegocio200JSONResponse(negocio), nil
}

// CambiarNegocio atiende PATCH /v1/negocio. La condición frente al IVA rige desde
// ahora: cada venta ya guardó la alícuota con la que se hizo (RN-32).
func (m *Manejador) CambiarNegocio(ctx context.Context, p contrato.CambiarNegocioRequestObject) (contrato.CambiarNegocioResponseObject, error) {
	var negocio contrato.Negocio
	err := m.Acceso.Escribir(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		cambios := sqlcgen.CambiarNegocioParams{ID: a.NegocioID, CondicionIva: (*string)(p.Body.CondicionIva)}
		if p.Body.Nombre != nil {
			nombre, err := limpiar(*p.Body.Nombre)
			if err != nil {
				return err
			}
			cambios.Nombre = &nombre
		}
		q := sqlcgen.New(tx)
		if err := q.CambiarNegocio(ctx, cambios); err != nil {
			return fmt.Errorf("cambiar el negocio: %w", err)
		}
		var err error
		negocio, err = verNegocio(ctx, q, a.NegocioID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CambiarNegocio200JSONResponse(negocio), nil
}

func verNegocio(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) (contrato.Negocio, error) {
	n, err := q.VerNegocio(ctx, id)
	if err != nil {
		return contrato.Negocio{}, fmt.Errorf("leer el negocio: %w", err)
	}
	return contrato.Negocio{
		Id: n.ID, Nombre: n.Nombre, ZonaHoraria: n.ZonaHoraria,
		CondicionIva: contrato.CondicionIva(n.CondicionIva), CreadoEn: n.CreadoEn,
	}, nil
}

// bloquear espera su turno para cambiar las sucursales, el equipo o el plan. Va
// siempre primero, antes de bloquear una sucursal o una invitación, y devuelve la
// suscripción como quedó después de lo que haya hecho el anterior.
func bloquear(ctx context.Context, q *sqlcgen.Queries, negocioID uuid.UUID) (planes.Suscripcion, error) {
	n, err := q.BloquearNegocio(ctx, negocioID)
	if err != nil {
		return planes.Suscripcion{}, fmt.Errorf("bloquear el negocio: %w", err)
	}
	s := planes.Suscripcion{
		PruebaHasta:           n.PruebaHasta,
		PlanVenceEn:           n.PlanVenceEn,
		BajaSolicitadaEn:      n.BajaSolicitadaEn,
		SucursalesContratadas: int(n.SucursalesContratadas),
	}
	if n.Plan != nil {
		s.Plan = planes.Plan(*n.Plan)
	}
	return s, nil
}

// leerZona rechaza también "" y "Local", que Go acepta: son la zona del servidor,
// no la del negocio.
func leerZona(pedida *string) (*time.Location, error) {
	nombre := zonaInicial
	if pedida != nil {
		nombre = *pedida
	}
	zona, err := time.LoadLocation(nombre)
	if err != nil || nombre == "" || nombre == "Local" {
		return nil, errZonaHoraria
	}
	return zona, nil
}

// limpiar le saca los espacios de las puntas a un nombre. El contrato ya exige
// alguna letra, pero deja pasar espacios raros, como el que no se corta.
func limpiar(nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return "", errSinNombre
	}
	return nombre, nil
}

func nuevoID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("generar el ID: %w", err)
	}
	return id, nil
}
