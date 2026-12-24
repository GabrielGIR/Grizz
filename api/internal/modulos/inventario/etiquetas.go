package inventario

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// Las categorías y los proveedores son listas de nombres: se crean, se renombran
// y se archivan.

var (
	errCategoriaRepetida = problema.Nuevo(http.StatusConflict, "categoria_repetida",
		"ya hay una categoría con ese nombre: usá esa, o sacala del archivo si no la ves")
	errCategoriaConProductos = problema.Nuevo(http.StatusConflict, "categoria_con_productos",
		"todavía hay productos en esta categoría: pasalos a otra o archivalos primero")
	errCategoriaArchivada = problema.Nuevo(http.StatusConflict, "categoria_archivada",
		"esa categoría está archivada: elegí otra o sacala del archivo")
	errProveedorRepetido = problema.Nuevo(http.StatusConflict, "proveedor_repetido",
		"ya hay un proveedor con ese nombre: usá ese, o sacalo del archivo si no lo ves")
)

// ListarCategorias atiende GET /v1/categorias.
func (m *Manejador) ListarCategorias(ctx context.Context, req contrato.ListarCategoriasRequestObject) (contrato.ListarCategoriasResponseObject, error) {
	var respuesta contrato.ListarCategorias200JSONResponse
	err := m.Acceso.Leer(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		filas, err := sqlcgen.New(tx).ListarCategorias(ctx, sqlcgen.ListarCategoriasParams{
			NegocioID: a.NegocioID, ConArchivadas: siVino(req.Params.Archivadas),
		})
		if err != nil {
			return fmt.Errorf("listar las categorías: %w", err)
		}
		respuesta = make(contrato.ListarCategorias200JSONResponse, 0, len(filas))
		for _, f := range filas {
			respuesta = append(respuesta, contrato.Etiqueta{Id: f.ID, Nombre: f.Nombre, Archivada: f.Archivada})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// CrearCategoria atiende POST /v1/categorias.
func (m *Manejador) CrearCategoria(ctx context.Context, req contrato.CrearCategoriaRequestObject) (contrato.CrearCategoriaResponseObject, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generar el ID: %w", err)
	}
	nombre := strings.TrimSpace(req.Body.Nombre)
	err = m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		err := sqlcgen.New(tx).CrearCategoria(ctx, sqlcgen.CrearCategoriaParams{
			ID: id, NegocioID: a.NegocioID, Nombre: nombre, CreadoPor: a.UsuarioID,
		})
		return conflictoDeCatalogo(err, "crear la categoría")
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearCategoria201JSONResponse{Id: id, Nombre: nombre}, nil
}

// CambiarCategoria atiende PATCH /v1/categorias/{id}.
func (m *Manejador) CambiarCategoria(ctx context.Context, req contrato.CambiarCategoriaRequestObject) (contrato.CambiarCategoriaResponseObject, error) {
	var respuesta contrato.CambiarCategoria200JSONResponse
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		f, err := q.CambiarCategoria(ctx, sqlcgen.CambiarCategoriaParams{
			NegocioID: a.NegocioID, ID: req.Id, Nombre: sinEspacios(req.Body.Nombre), Archivada: req.Body.Archivada,
		})
		if err != nil {
			return conflictoDeCatalogo(err, "cambiar la categoría")
		}
		if siVino(req.Body.Archivada) {
			// Se mira después del cambio, que bloqueó la fila: ya nadie puede
			// sumarle un producto. Si había alguno, el error deshace todo.
			hay, err := q.HayProductosEnCategoria(ctx, sqlcgen.HayProductosEnCategoriaParams{NegocioID: a.NegocioID, CategoriaID: req.Id})
			if err != nil {
				return fmt.Errorf("buscar productos en la categoría: %w", err)
			}
			if hay {
				return errCategoriaConProductos
			}
		}
		respuesta = contrato.CambiarCategoria200JSONResponse{Id: f.ID, Nombre: f.Nombre, Archivada: f.Archivada}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// ListarProveedores atiende GET /v1/proveedores.
func (m *Manejador) ListarProveedores(ctx context.Context, req contrato.ListarProveedoresRequestObject) (contrato.ListarProveedoresResponseObject, error) {
	var respuesta contrato.ListarProveedores200JSONResponse
	err := m.Acceso.Leer(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).ListarProveedores(ctx, sqlcgen.ListarProveedoresParams{
			NegocioID: a.NegocioID, ConArchivados: siVino(req.Params.Archivadas),
		})
		if err != nil {
			return fmt.Errorf("listar los proveedores: %w", err)
		}
		respuesta = make(contrato.ListarProveedores200JSONResponse, 0, len(filas))
		for _, f := range filas {
			respuesta = append(respuesta, contrato.Etiqueta{Id: f.ID, Nombre: f.Nombre, Archivada: f.Archivado})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// CrearProveedor atiende POST /v1/proveedores.
func (m *Manejador) CrearProveedor(ctx context.Context, req contrato.CrearProveedorRequestObject) (contrato.CrearProveedorResponseObject, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("generar el ID: %w", err)
	}
	nombre := strings.TrimSpace(req.Body.Nombre)
	err = m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		err := sqlcgen.New(tx).CrearProveedor(ctx, sqlcgen.CrearProveedorParams{
			ID: id, NegocioID: a.NegocioID, Nombre: nombre, CreadoPor: a.UsuarioID,
		})
		return conflictoDeCatalogo(err, "crear el proveedor")
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearProveedor201JSONResponse{Id: id, Nombre: nombre}, nil
}

// CambiarProveedor atiende PATCH /v1/proveedores/{id}.
func (m *Manejador) CambiarProveedor(ctx context.Context, req contrato.CambiarProveedorRequestObject) (contrato.CambiarProveedorResponseObject, error) {
	var respuesta contrato.CambiarProveedor200JSONResponse
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		f, err := sqlcgen.New(tx).CambiarProveedor(ctx, sqlcgen.CambiarProveedorParams{
			NegocioID: a.NegocioID, ID: req.Id, Nombre: sinEspacios(req.Body.Nombre), Archivado: req.Body.Archivada,
		})
		if err != nil {
			return conflictoDeCatalogo(err, "cambiar el proveedor")
		}
		respuesta = contrato.CambiarProveedor200JSONResponse{Id: f.ID, Nombre: f.Nombre, Archivada: f.Archivado}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// conflictoDeCatalogo traduce lo que la base rechazó al guardar algo del
// catálogo. Sin error devuelve nil.
//
// Los códigos repetidos se buscan antes de guardar, para decir cuál es: acá solo
// llega el que otra persona guardó un instante antes.
func conflictoDeCatalogo(err error, haciendo string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) || db.NoExiste(err) {
		return acceso.ErrNoExiste
	}
	restriccion, _ := db.Repetido(err)
	switch restriccion {
	case "categorias_nombre":
		return errCategoriaRepetida
	case "proveedores_nombre":
		return errProveedorRepetido
	case "variantes_sku":
		return errSKURepetido
	case "variantes_codigo_barras":
		return errCodigoRepetido
	case "productos_pkey":
		return acceso.ErrRepetido
	}
	return fmt.Errorf("%s: %w", haciendo, err)
}

// sinEspacios limpia un campo opcional.
func sinEspacios(texto *string) *string {
	if texto == nil {
		return nil
	}
	limpio := strings.TrimSpace(*texto)
	return &limpio
}

// siVino es el valor de una opción, o false si no la mandaron.
func siVino(opcion *bool) bool { return opcion != nil && *opcion }
