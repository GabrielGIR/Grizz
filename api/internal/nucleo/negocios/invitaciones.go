package negocios

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errLinkInexistente = problema.Nuevo(http.StatusNotFound, "invitacion_inexistente",
		"ese link no es válido: fijate de copiarlo entero o pedile otro al dueño")
	errLinkUsado    = problema.Nuevo(http.StatusGone, "invitacion_usada", "ese link ya se usó: pedile otro al dueño")
	errLinkRevocado = problema.Nuevo(http.StatusGone, "invitacion_revocada", "ese link se anuló: pedile otro al dueño")
	errLinkVencido  = problema.Nuevo(http.StatusGone, "invitacion_vencida", "ese link venció: pedile otro al dueño")

	errYaTrabaja  = problema.Nuevo(http.StatusConflict, "ya_es_miembro", "ya trabajás en este negocio")
	errYaAceptada = problema.Nuevo(http.StatusConflict, "invitacion_aceptada",
		"esa invitación ya se aceptó: para quitarle el acceso, dale de baja en el equipo")
	errEquipoCompleto = problema.Nuevo(http.StatusPaymentRequired, "limite_usuarios",
		"el equipo ya está completo: el dueño tiene que pasar a un plan más grande o dar de baja a alguien")
)

// largoToken son 256 bits al azar: imposible de adivinar.
const largoToken = 32

// ListarInvitaciones atiende GET /v1/invitaciones. Muestra solo las que todavía
// sirven, sin el código: la base no lo tiene.
func (m *Manejador) ListarInvitaciones(ctx context.Context, p contrato.ListarInvitacionesRequestObject) (contrato.ListarInvitacionesResponseObject, error) {
	var respuesta contrato.ListarInvitaciones200JSONResponse
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).InvitacionesPendientes(ctx, a.NegocioID)
		if err != nil {
			return fmt.Errorf("listar las invitaciones: %w", err)
		}
		respuesta = make(contrato.ListarInvitaciones200JSONResponse, 0, len(filas))
		for _, f := range filas {
			respuesta = append(respuesta, aInvitacion(sqlcgen.VerInvitacionRow(f)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// CrearInvitacion atiende POST /v1/invitaciones (CU-02). El límite de usuarios no
// se mira acá sino al aceptar, que es cuando se suma alguien (RN-26).
func (m *Manejador) CrearInvitacion(ctx context.Context, p contrato.CrearInvitacionRequestObject) (contrato.CrearInvitacionResponseObject, error) {
	token := make([]byte, largoToken)
	if _, err := rand.Read(token); err != nil {
		return nil, fmt.Errorf("generar el token: %w", err)
	}
	var invitacion contrato.Invitacion
	err := m.Acceso.Escribir(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		if err := a.Operar(ctx, tx, p.Body.SucursalId); err != nil {
			return err
		}
		id, err := nuevoID()
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		err = q.CrearInvitacion(ctx, sqlcgen.CrearInvitacionParams{
			ID: id, NegocioID: a.NegocioID, TokenHash: hashDe(token),
			Rol: string(p.Body.Rol), SucursalID: p.Body.SucursalId, CreadoPor: a.UsuarioID,
		})
		if err != nil {
			return fmt.Errorf("crear la invitación: %w", err)
		}
		i, err := verInvitacion(ctx, q, a.NegocioID, id)
		invitacion = aInvitacion(i)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearInvitacion201JSONResponse{Invitacion: invitacion, Codigo: escribirCodigo(p.Params.XNegocioId, token)}, nil
}

// RevocarInvitacion atiende POST /v1/invitaciones/{id}/revocar. Usa Leer porque
// también vale con la cuenta en solo lectura (ADR-0023).
func (m *Manejador) RevocarInvitacion(ctx context.Context, p contrato.RevocarInvitacionRequestObject) (contrato.RevocarInvitacionResponseObject, error) {
	var invitacion contrato.Invitacion
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		// Primero se intenta y después se mira: si alguien la está aceptando, el
		// UPDATE espera y ya no la encuentra pendiente.
		if err := q.RevocarInvitacion(ctx, sqlcgen.RevocarInvitacionParams{NegocioID: a.NegocioID, ID: p.Id}); err != nil {
			return fmt.Errorf("revocar la invitación: %w", err)
		}
		i, err := verInvitacion(ctx, q, a.NegocioID, p.Id)
		if err != nil {
			return err
		}
		if i.Usada {
			return errYaAceptada
		}
		invitacion = aInvitacion(i)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return contrato.RevocarInvitacion200JSONResponse(invitacion), nil
}

// AceptarInvitacion atiende POST /v1/invitaciones/aceptar (CU-03). La persona
// todavía no trabaja en el negocio, así que no pasa por el control de acceso: lo
// que la autoriza es el código.
func (m *Manejador) AceptarInvitacion(ctx context.Context, p contrato.AceptarInvitacionRequestObject) (contrato.AceptarInvitacionResponseObject, error) {
	quien, err := auth.DeContexto(ctx)
	if err != nil {
		return nil, err
	}
	negocioID, token, err := leerCodigo(p.Body.Codigo)
	if err != nil {
		return nil, err
	}
	var membresia contrato.Membresia
	err = m.Acceso.BD.EnUsuario(ctx, quien, func(tx pgx.Tx, u db.Usuario) (err error) {
		if err := db.ElegirNegocio(ctx, tx, negocioID); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		invitacion, err := revisarInvitacion(ctx, q, negocioID, u.ID, token)
		if err != nil {
			return err
		}
		membresia, err = aceptar(ctx, q, negocioID, u.ID, invitacion)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.AceptarInvitacion200JSONResponse(membresia), nil
}

// revisarInvitacion busca la del token y controla que esa persona pueda entrar.
//
// Bloquea primero el negocio y después la invitación, siempre en ese orden: dos
// personas con el mismo link, o con el último lugar del equipo, pasan de a una.
func revisarInvitacion(ctx context.Context, q *sqlcgen.Queries, negocioID, usuarioID uuid.UUID, token []byte) (sqlcgen.BloquearInvitacionRow, error) {
	var i sqlcgen.BloquearInvitacionRow
	s, err := bloquear(ctx, q, negocioID)
	if err == nil {
		i, err = q.BloquearInvitacion(ctx, sqlcgen.BloquearInvitacionParams{NegocioID: negocioID, TokenHash: hashDe(token)})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return i, errLinkInexistente // no se dice si lo que falta es el negocio
	}
	if err != nil {
		return i, fmt.Errorf("buscar la invitación: %w", err)
	}

	yaTrabaja, err := q.YaEsMiembro(ctx, sqlcgen.YaEsMiembroParams{NegocioID: negocioID, UsuarioID: usuarioID})
	if err != nil {
		return i, fmt.Errorf("buscar la membresía: %w", err)
	}
	uso, err := q.Uso(ctx, negocioID)
	if err != nil {
		return i, fmt.Errorf("contar al equipo: %w", err)
	}
	ahora := time.Now()
	maximo, limitado := s.MaxUsuarios(ahora)
	switch {
	// Va antes que el estado del link: a quien ya lo aceptó y vuelve a tocarlo le
	// sirve más saber que está adentro que "ese link ya se usó".
	case yaTrabaja:
		return i, errYaTrabaja
	case i.Usada:
		return i, errLinkUsado
	case i.Revocada:
		return i, errLinkRevocado
	case i.Vencida:
		return i, errLinkVencido
	case s.SoloLectura(ahora):
		return i, acceso.ErrSoloLectura
	case limitado && int(uso.Usuarios) >= maximo:
		return i, errEquipoCompleto
	}
	return i, nil
}

// aceptar suma a la persona y marca la invitación como usada.
func aceptar(ctx context.Context, q *sqlcgen.Queries, negocioID, usuarioID uuid.UUID, i sqlcgen.BloquearInvitacionRow) (contrato.Membresia, error) {
	err := sumarMiembro(ctx, q, sqlcgen.CrearMembresiaParams{
		NegocioID: negocioID, UsuarioID: usuarioID, Rol: i.Rol, SucursalID: &i.SucursalID, CreadoPor: i.CreadoPor,
	})
	if err != nil {
		return contrato.Membresia{}, err
	}
	err = q.UsarInvitacion(ctx, sqlcgen.UsarInvitacionParams{NegocioID: negocioID, ID: i.ID, UsadaPor: &usuarioID})
	if err != nil {
		return contrato.Membresia{}, fmt.Errorf("marcar la invitación: %w", err)
	}
	n, err := verNegocio(ctx, q, negocioID)
	if err != nil {
		return contrato.Membresia{}, err
	}
	return contrato.Membresia{
		Negocio:    contrato.NegocioPropio{Id: n.Id, Nombre: n.Nombre, ZonaHoraria: n.ZonaHoraria},
		Rol:        contrato.Rol(i.Rol),
		SucursalId: &i.SucursalID,
	}, nil
}

func verInvitacion(ctx context.Context, q *sqlcgen.Queries, negocioID, id uuid.UUID) (sqlcgen.VerInvitacionRow, error) {
	i, err := q.VerInvitacion(ctx, sqlcgen.VerInvitacionParams{NegocioID: negocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return i, acceso.ErrNoExiste
	}
	if err != nil {
		return i, fmt.Errorf("leer la invitación: %w", err)
	}
	return i, nil
}

func aInvitacion(i sqlcgen.VerInvitacionRow) contrato.Invitacion {
	return contrato.Invitacion{
		Id: i.ID, Rol: contrato.RolInvitado(i.Rol), SucursalId: i.SucursalID, VenceEn: i.VenceEn, CreadoEn: i.CreadoEn,
	}
}

// escribirCodigo arma lo que va en el link: "<negocio>.<token>". Lleva el negocio
// porque sin él RLS no deja ver la invitación.
func escribirCodigo(negocioID uuid.UUID, token []byte) string {
	return negocioID.String() + "." + base64.RawURLEncoding.EncodeToString(token)
}

func leerCodigo(codigo string) (negocioID uuid.UUID, token []byte, err error) {
	negocio, resto, _ := strings.Cut(strings.TrimSpace(codigo), ".")
	if negocioID, err = uuid.Parse(negocio); err != nil {
		return negocioID, nil, errLinkInexistente
	}
	if token, err = base64.RawURLEncoding.DecodeString(resto); err != nil || len(token) != largoToken {
		return negocioID, nil, errLinkInexistente
	}
	return negocioID, token, nil
}

// hashDe es lo que guarda la base en lugar del token: quien la lea no puede usar
// una invitación. No hace falta un hash lento como con una contraseña, porque
// 256 bits al azar no se adivinan probando.
func hashDe(token []byte) []byte {
	h := sha256.Sum256(token)
	return h[:]
}
