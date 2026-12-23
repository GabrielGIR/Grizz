// Package usuarios atiende lo que una persona hace con su propia cuenta.
package usuarios

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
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
	err = m.BD.EnUsuario(ctx, quien, func(_ pgx.Tx, u db.Usuario) error {
		respuesta = contrato.VerMiUsuario200JSONResponse{Id: u.ID, Email: u.Email, Nombre: u.Nombre}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}
