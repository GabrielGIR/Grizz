package inventario

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
)

// errConErrores deshace la importación. No le llega a nadie: Importar responde
// con el informe.
var errConErrores = errors.New("la planilla tiene errores")

// Importar atiende POST /v1/importaciones (CU-07). Sin confirmar, revisa y no
// guarda nada.
func (m *Manejador) Importar(ctx context.Context, req contrato.ImportarRequestObject) (contrato.ImportarResponseObject, error) {
	b := *req.Body
	var informe contrato.ImportacionInforme
	if !b.Confirmar {
		err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) (err error) {
			if err := exigirImportar(ctx, tx, a, b); err != nil {
				return err
			}
			_, informe, err = revisarPlanilla(ctx, tx, a, b.Csv)
			return err
		})
		if err != nil {
			return nil, err
		}
		return contrato.Importar200JSONResponse(informe), nil
	}

	confirmado, _, err := acceso.CrearDocumento(ctx, m.Acceso, req.Params.XNegocioId, b.Id, b, acceso.Documento[contrato.ImportacionInforme]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDeImportacion(ctx, sqlcgen.HashDeImportacionParams{NegocioID: req.Params.XNegocioId, ID: b.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			if err := exigirImportar(ctx, tx, a, b); err != nil {
				return err
			}
			nueva, revisado, err := revisarPlanilla(ctx, tx, a, b.Csv)
			if err != nil {
				return err
			}
			if revisado.TotalErrores > 0 {
				informe = revisado
				return errConErrores
			}
			return guardarImportacion(ctx, tx, a, b, hash, nueva)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.ImportacionInforme, error) {
			return leerImportacion(ctx, tx, a, b.Id)
		},
	})
	if errors.Is(err, errConErrores) {
		return contrato.Importar200JSONResponse(informe), nil
	}
	if err != nil {
		return nil, err
	}
	return contrato.Importar200JSONResponse(confirmado), nil
}

// exigirImportar controla quién importa y si su plan lo deja. La primera
// importación del negocio es gratis; las demás son de Pro.
func exigirImportar(ctx context.Context, tx pgx.Tx, a acceso.Actor, b contrato.ImportacionPedida) error {
	if err := a.ExigirRol(acceso.Dueno); err != nil {
		return err
	}
	// Desde acá, las importaciones del negocio van de a una. El negocio antes que la
	// sucursal, como al archivarla o al elegir un plan: al revés se quedarían
	// esperando entre sí.
	q := sqlcgen.New(tx)
	if _, err := q.BloquearNegocioParaImportar(ctx, a.NegocioID); err != nil {
		return fmt.Errorf("bloquear el negocio: %w", err)
	}
	if err := a.Operar(ctx, tx, b.SucursalId); err != nil {
		return err
	}
	if b.Confirmar {
		// Mientras esperaba pudo haber terminado este mismo pedido, mandado dos
		// veces. Hay que verlo antes de revisar: si no, sus propios productos
		// aparecerían como repetidos.
		_, err := q.HashDeImportacion(ctx, sqlcgen.HashDeImportacionParams{NegocioID: a.NegocioID, ID: b.Id})
		if err == nil {
			return acceso.ErrRepetido
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("buscar la importación: %w", err)
		}
	}
	hay, err := q.HayImportaciones(ctx, a.NegocioID)
	if err != nil {
		return fmt.Errorf("buscar otras importaciones: %w", err)
	}
	if hay && a.ExigirFuncion(planes.ImportarCSV) != nil {
		return acceso.ErrFuncion.ConDetalle("la primera importación es gratis y ya la usaste: para hacer otra necesitás el plan Pro")
	}
	return nil
}

// guardarImportacion guarda todo por lotes, con una sentencia por tabla: con
// 5.000 filas, de a una no entraría en los 25 segundos de la Lambda (ADR-0028).
func guardarImportacion(ctx context.Context, tx pgx.Tx, a acceso.Actor, b contrato.ImportacionPedida, hash []byte, nueva importacion) error {
	q := sqlcgen.New(tx)
	creadas, err := q.CrearImportacion(ctx, sqlcgen.CrearImportacionParams{
		ID: b.Id, NegocioID: a.NegocioID, SucursalID: b.SucursalId, Filas: int32(nueva.Filas), HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("guardar la importación: %w", err)
	}
	if creadas == 0 {
		return acceso.ErrRepetido
	}
	err = q.CrearCategorias(ctx, sqlcgen.CrearCategoriasParams{
		NegocioID: a.NegocioID, CreadoPor: a.UsuarioID, Ids: nueva.CategoriaIDs, Nombres: nueva.Categorias,
	})
	if err != nil {
		return conflictoDeCatalogo(err, "guardar las categorías")
	}
	if err := guardarProductos(ctx, tx, a, nueva.Productos); err != nil {
		return err
	}
	if err := guardarVariantes(ctx, tx, a, nueva.Variantes); err != nil {
		return err
	}
	// El stock entra en una sucursal, pero el precio vale en todas, como al crear
	// un producto a mano (RN-12).
	sucursales, err := q.SucursalesActivas(ctx, a.NegocioID)
	if err != nil {
		return fmt.Errorf("listar las sucursales: %w", err)
	}
	precios := make([]contrato.PrecioNuevo, 0, len(nueva.Variantes)*len(sucursales))
	for _, s := range sucursales {
		for _, v := range nueva.Variantes {
			precios = append(precios, contrato.PrecioNuevo{SucursalId: s, VarianteId: v.ID, Precio: v.Precio})
		}
	}
	if _, err := guardarPrecios(ctx, tx, a, precios); err != nil {
		return err
	}
	return cargarStockInicial(ctx, tx, a, b, nueva)
}

// cargarStockInicial hace lo mismo que aplicar, pero para todas las variantes
// juntas. Se puede porque las acaba de crear esta transacción: no hay un saldo
// ni un costo anterior para promediar, y nadie más las ve todavía, así que
// tampoco hay con quién cruzarse.
//
// De lo que viene con cantidad 0 queda solo el costo, sin movimiento.
func cargarStockInicial(ctx context.Context, tx pgx.Tx, a acceso.Actor, b contrato.ImportacionPedida, nueva importacion) error {
	var variantes, movimientos []uuid.UUID
	for _, v := range nueva.Variantes {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generar el ID: %w", err)
		}
		variantes, movimientos = append(variantes, v.ID), append(movimientos, id)
	}
	q := sqlcgen.New(tx)
	err := q.CargarStockInicial(ctx, sqlcgen.CargarStockInicialParams{
		NegocioID: a.NegocioID, SucursalID: b.SucursalId, Variantes: variantes, Cantidades: nueva.Cantidades, Costos: nueva.Costos,
	})
	if err != nil {
		return fmt.Errorf("cargar el stock: %w", err)
	}
	err = q.AnotarCargaInicial(ctx, sqlcgen.AnotarCargaInicialParams{
		NegocioID: a.NegocioID, SucursalID: b.SucursalId, Tipo: cargaInicial, DocumentoID: b.Id, CreadoPor: a.UsuarioID,
		Ids: movimientos, Variantes: variantes, Cantidades: nueva.Cantidades, Costos: nueva.Costos,
	})
	if err != nil {
		return fmt.Errorf("anotar los movimientos: %w", err)
	}
	return nil
}

func leerImportacion(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.ImportacionInforme, error) {
	if err := a.ExigirRol(acceso.Dueno); err != nil {
		return contrato.ImportacionInforme{}, err
	}
	f, err := sqlcgen.New(tx).ImportacionConfirmada(ctx, sqlcgen.ImportacionConfirmadaParams{NegocioID: a.NegocioID, ID: id})
	if err != nil {
		return contrato.ImportacionInforme{}, fmt.Errorf("leer la importación: %w", err)
	}
	return contrato.ImportacionInforme{
		Confirmada: true, Filas: int(f.Filas), Productos: int(f.Productos), CategoriasNuevas: f.CategoriasNuevas, Errores: []contrato.ErrorDeFila{},
	}, nil
}
