// Package usuarios atiende lo que una persona hace con su propia cuenta.
package usuarios

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/usuarios/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
)

// Manejador atiende las rutas de usuarios.
type Manejador struct{ BD *db.DB }

// VerMiUsuario atiende GET /v1/me.
func (m *Manejador) VerMiUsuario(ctx context.Context, _ contrato.VerMiUsuarioRequestObject) (contrato.VerMiUsuarioResponseObject, error) {
	quien, err := auth.DeContexto(ctx)
	if err != nil {
		return nil, err
	}

	var respuesta contrato.VerMiUsuario200JSONResponse
	err = m.BD.EnUsuario(ctx, quien, func(tx pgx.Tx, u db.Usuario) error {
		filas, err := sqlcgen.New(tx).MisNegocios(ctx, u.ID)
		if err != nil {
			return fmt.Errorf("listar los negocios: %w", err)
		}
		respuesta.Usuario = contrato.Usuario{Id: u.ID, Email: u.Email, Nombre: u.Nombre}
		// make y no nil: una lista vacía tiene que llegar como [], no como null.
		respuesta.Membresias = make([]contrato.Membresia, 0, len(filas))
		for _, f := range filas {
			respuesta.Membresias = append(respuesta.Membresias, contrato.Membresia{
				Negocio:    contrato.NegocioPropio{Id: f.ID, Nombre: f.Nombre, ZonaHoraria: f.ZonaHoraria},
				Rol:        contrato.Rol(f.Rol),
				SucursalId: f.SucursalID,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}
