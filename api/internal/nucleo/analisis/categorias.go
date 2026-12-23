package analisis

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var errCategoriaRepetida = problema.Nuevo(http.StatusConflict, "nombre_repetido",
	"ya hay una categoría de gasto con ese nombre: usá esa (puede estar archivada) o elegí otro")

// ListarGastoCategorias atiende GET /v1/gasto-categorias.
func (m *Manejador) ListarGastoCategorias(ctx context.Context, r contrato.ListarGastoCategoriasRequestObject) (contrato.ListarGastoCategoriasResponseObject, error) {
	var categorias contrato.ListarGastoCategorias200JSONResponse
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).ListarGastoCategorias(ctx, sqlcgen.ListarGastoCategoriasParams{
			NegocioID: a.NegocioID, Archivadas: r.Params.Archivadas != nil && *r.Params.Archivadas,
		})
		if err != nil {
			return fmt.Errorf("listar las categorías de gasto: %w", err)
		}
		categorias = make([]contrato.Etiqueta, 0, len(filas))
		for _, f := range filas {
			categorias = append(categorias, contrato.Etiqueta{Id: f.ID, Nombre: f.Nombre, Archivada: f.Archivada})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return categorias, nil
}

// CrearGastoCategoria atiende POST /v1/gasto-categorias.
func (m *Manejador) CrearGastoCategoria(ctx context.Context, r contrato.CrearGastoCategoriaRequestObject) (contrato.CrearGastoCategoriaResponseObject, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generar el ID: %w", err)
	}
	nombre := strings.TrimSpace(r.Body.Nombre)
	err = m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		err := sqlcgen.New(tx).CrearGastoCategoria(ctx, sqlcgen.CrearGastoCategoriaParams{
			ID: id, NegocioID: a.NegocioID, Nombre: nombre, CreadoPor: a.UsuarioID,
		})
		return alGuardarCategoria(err)
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearGastoCategoria201JSONResponse{Id: id, Nombre: nombre}, nil
}

// CambiarGastoCategoria atiende PATCH /v1/gasto-categorias/{id}. Los gastos ya
// cargados siguen en la categoría, aunque se archive.
func (m *Manejador) CambiarGastoCategoria(ctx context.Context, r contrato.CambiarGastoCategoriaRequestObject) (contrato.CambiarGastoCategoriaResponseObject, error) {
	nombre := r.Body.Nombre
	if nombre != nil {
		limpio := strings.TrimSpace(*nombre)
		nombre = &limpio
	}
	var respuesta contrato.CambiarGastoCategoria200JSONResponse
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		c, err := sqlcgen.New(tx).CambiarGastoCategoria(ctx, sqlcgen.CambiarGastoCategoriaParams{
			NegocioID: a.NegocioID, ID: r.Id, Nombre: nombre, Archivada: r.Body.Archivada,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return acceso.ErrNoExiste
		}
		respuesta = contrato.CambiarGastoCategoria200JSONResponse{Id: c.ID, Nombre: c.Nombre, Archivada: c.Archivada}
		return alGuardarCategoria(err)
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

func alGuardarCategoria(err error) error {
	if _, repetido := db.Repetido(err); repetido {
		return errCategoriaRepetida
	}
	if err != nil {
		return fmt.Errorf("guardar la categoría de gasto: %w", err)
	}
	return nil
}
