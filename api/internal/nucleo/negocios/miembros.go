package negocios

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/negocios/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var errBajaDelDueno = problema.Nuevo(http.StatusConflict, "baja_del_dueno",
	"al dueño no se lo puede dar de baja: para cerrar la cuenta, pedí la baja del negocio")

// ListarMiembros atiende GET /v1/miembros.
func (m *Manejador) ListarMiembros(ctx context.Context, p contrato.ListarMiembrosRequestObject) (contrato.ListarMiembrosResponseObject, error) {
	var respuesta contrato.ListarMiembros200JSONResponse
	err := m.Acceso.Leer(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		equipo, err := sqlcgen.New(tx).Equipo(ctx, a.NegocioID)
		if err != nil {
			return fmt.Errorf("listar al equipo: %w", err)
		}
		respuesta = make(contrato.ListarMiembros200JSONResponse, 0, len(equipo))
		for _, e := range equipo {
			respuesta = append(respuesta, aMiembro(sqlcgen.MiembrosRow(e)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// DarDeBajaMiembro atiende POST /v1/miembros/{id}/baja. No hay nada más que hacer
// para sacarle el acceso: la membresía se controla en cada request (CU-04).
func (m *Manejador) DarDeBajaMiembro(ctx context.Context, p contrato.DarDeBajaMiembroRequestObject) (contrato.DarDeBajaMiembroResponseObject, error) {
	var miembro contrato.Miembro
	err := m.Acceso.Escribir(ctx, p.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		filas, err := darDeBaja(ctx, sqlcgen.New(tx), a.NegocioID, []uuid.UUID{p.Id})
		if err != nil {
			return err
		}
		miembro = aMiembro(filas[0])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return contrato.DarDeBajaMiembro200JSONResponse(miembro), nil
}

// darDeBaja les quita el acceso y devuelve quiénes son. A quien ya no estaba no
// le cambia nada. Devuelve ErrNoExiste si falta alguno; no admite IDs repetidos.
func darDeBaja(ctx context.Context, q *sqlcgen.Queries, negocioID uuid.UUID, ids []uuid.UUID) ([]sqlcgen.MiembrosRow, error) {
	miembros, err := q.Miembros(ctx, sqlcgen.MiembrosParams{NegocioID: negocioID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("buscar a los miembros: %w", err)
	}
	if len(miembros) < len(ids) {
		return nil, acceso.ErrNoExiste
	}
	for _, m := range miembros {
		if m.Rol == acceso.Dueno {
			return nil, errBajaDelDueno
		}
	}
	if err := q.DarDeBaja(ctx, sqlcgen.DarDeBajaParams{NegocioID: negocioID, Ids: ids}); err != nil {
		return nil, fmt.Errorf("dar de baja: %w", err)
	}
	return miembros, nil
}

// sumarMiembro le da acceso a una persona. Pone el ID de la membresía.
func sumarMiembro(ctx context.Context, q *sqlcgen.Queries, nuevo sqlcgen.CrearMembresiaParams) (err error) {
	if nuevo.ID, err = nuevoID(); err != nil {
		return err
	}
	if err := q.CrearMembresia(ctx, nuevo); err != nil {
		return fmt.Errorf("sumar al miembro: %w", err)
	}
	return nil
}

func aMiembro(m sqlcgen.MiembrosRow) contrato.Miembro {
	return contrato.Miembro{
		Id:         m.ID,
		Usuario:    contrato.Usuario{Id: m.UsuarioID, Email: m.Email, Nombre: m.Nombre},
		Rol:        contrato.Rol(m.Rol),
		SucursalId: m.SucursalID,
		Desde:      m.CreadoEn,
	}
}
