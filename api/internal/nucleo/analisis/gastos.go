package analisis

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errMontoCero          = problema.Nuevo(http.StatusUnprocessableEntity, "monto_cero", "el monto tiene que ser mayor que cero")
	errGastoFuturo        = problema.Nuevo(http.StatusUnprocessableEntity, "fecha_futura", "la fecha del gasto no puede ser posterior a hoy")
	errGastoViejo         = problema.Nuevo(http.StatusUnprocessableEntity, "fecha_muy_vieja", "revisá el año del gasto: es demasiado viejo")
	errCategoriaArchivada = problema.Nuevo(http.StatusConflict, "categoria_archivada",
		"esa categoría de gasto está archivada: elegí otra o desarchivala")
)

// elGastoMasViejo ataja un año mal escrito, como 0206. Sin este límite, el
// dashboard ofrecería siglos de meses vacíos.
var elGastoMasViejo = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// ListarGastos atiende GET /v1/gastos.
func (m *Manejador) ListarGastos(ctx context.Context, r contrato.ListarGastosRequestObject) (contrato.ListarGastosResponseObject, error) {
	var respuesta contrato.ListarGastos200JSONResponse
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		mes, err := leerMes(a, r.Params.Mes)
		if err != nil {
			return err
		}
		gastos, err := gastosDelMes(ctx, tx, a, mes)
		if err != nil {
			return err
		}
		total := decimal.Zero
		for _, g := range gastos {
			if g.AnuladoEn == nil {
				total = total.Add(g.Monto)
			}
		}
		respuesta = contrato.ListarGastos200JSONResponse{Mes: nombreDelMes(mes), Total: total, Gastos: gastos}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// gastosDelMes incluye los anulados.
func gastosDelMes(ctx context.Context, tx pgx.Tx, a acceso.Actor, mes time.Time) ([]contrato.Gasto, error) {
	filas, err := sqlcgen.New(tx).ListarGastos(ctx, sqlcgen.ListarGastosParams{
		NegocioID: a.NegocioID, Desde: mes, Hasta: mes.AddDate(0, 1, 0),
	})
	if err != nil {
		return nil, fmt.Errorf("listar los gastos: %w", err)
	}
	gastos := make([]contrato.Gasto, 0, len(filas))
	for _, f := range filas {
		gastos = append(gastos, aGasto(sqlcgen.VerGastoRow(f)))
	}
	return gastos, nil
}

// RegistrarGasto atiende POST /v1/gastos (CU-17).
func (m *Manejador) RegistrarGasto(ctx context.Context, r contrato.RegistrarGastoRequestObject) (contrato.RegistrarGastoResponseObject, error) {
	pedido := *r.Body
	if !pedido.Monto.IsPositive() {
		return nil, errMontoCero
	}
	gasto, nuevo, err := acceso.CrearDocumento(ctx, m.Acceso, r.Params.XNegocioId, pedido.Id, pedido, acceso.Documento[contrato.Gasto]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDelGasto(ctx, sqlcgen.HashDelGastoParams{NegocioID: r.Params.XNegocioId, ID: pedido.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			return crearGasto(ctx, tx, a, pedido, hash)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.Gasto, error) {
			// Un reintento no pasa por Crear: el rol se controla también acá.
			if err := a.ExigirRol(acceso.Dueno); err != nil {
				return contrato.Gasto{}, err
			}
			return verGasto(ctx, tx, a, pedido.Id)
		},
	})
	if err != nil {
		return nil, err
	}
	if nuevo {
		return contrato.RegistrarGasto201JSONResponse(gasto), nil
	}
	return contrato.RegistrarGasto200JSONResponse(gasto), nil
}

func crearGasto(ctx context.Context, tx pgx.Tx, a acceso.Actor, pedido contrato.GastoNuevo, hash []byte) error {
	if err := a.ExigirRol(acceso.Dueno); err != nil {
		return err
	}
	if pedido.Fecha.After(a.Hoy()) {
		return errGastoFuturo
	}
	if pedido.Fecha.Before(elGastoMasViejo) {
		return errGastoViejo
	}
	if pedido.SucursalId != nil {
		if err := a.Operar(ctx, tx, *pedido.SucursalId); err != nil {
			return err
		}
	}

	q := sqlcgen.New(tx)
	archivada, err := q.GastoCategoriaArchivada(ctx, sqlcgen.GastoCategoriaArchivadaParams{NegocioID: a.NegocioID, ID: pedido.CategoriaId})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return acceso.ErrNoExiste
	case err != nil:
		return fmt.Errorf("buscar la categoría de gasto: %w", err)
	case archivada:
		return errCategoriaArchivada
	}

	descripcion := ""
	if pedido.Descripcion != nil {
		descripcion = strings.TrimSpace(*pedido.Descripcion)
	}
	creados, err := q.CrearGasto(ctx, sqlcgen.CrearGastoParams{
		ID: pedido.Id, NegocioID: a.NegocioID, SucursalID: pedido.SucursalId, CategoriaID: pedido.CategoriaId,
		Fecha: pedido.Fecha.Time, Descripcion: descripcion, Monto: pedido.Monto, HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("registrar el gasto: %w", err)
	}
	if creados == 0 {
		return acceso.ErrRepetido
	}
	return nil
}

// AnularGasto atiende POST /v1/gastos/{id}/anular. Anular uno ya anulado lo
// devuelve como estaba.
func (m *Manejador) AnularGasto(ctx context.Context, r contrato.AnularGastoRequestObject) (contrato.AnularGastoResponseObject, error) {
	var gasto contrato.Gasto
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		err := sqlcgen.New(tx).AnularGasto(ctx, sqlcgen.AnularGastoParams{
			NegocioID: a.NegocioID, ID: r.Id, UsuarioID: a.UsuarioID, Motivo: strings.TrimSpace(r.Body.Motivo),
		})
		if err != nil {
			return fmt.Errorf("anular el gasto: %w", err)
		}
		gasto, err = verGasto(ctx, tx, a, r.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.AnularGasto200JSONResponse(gasto), nil
}

func verGasto(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Gasto, error) {
	f, err := sqlcgen.New(tx).VerGasto(ctx, sqlcgen.VerGastoParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Gasto{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Gasto{}, fmt.Errorf("buscar el gasto: %w", err)
	}
	return aGasto(f), nil
}

func aGasto(f sqlcgen.VerGastoRow) contrato.Gasto {
	return contrato.Gasto{
		Id:              f.ID,
		Fecha:           types.Date{Time: f.Fecha},
		Categoria:       contrato.Referencia{Id: f.CategoriaID, Nombre: f.Categoria},
		Monto:           f.Monto,
		Descripcion:     f.Descripcion,
		SucursalId:      f.SucursalID,
		Usuario:         f.Usuario,
		AnuladoEn:       f.AnuladoEn,
		MotivoAnulacion: f.MotivoAnulacion,
	}
}
