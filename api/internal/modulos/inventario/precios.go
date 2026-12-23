package inventario

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// maxPrecios es cuántos se pueden cambiar de una vez. Es el límite del contrato
// en PUT /v1/precios: una vista previa más larga no se podría confirmar.
const maxPrecios = 5000

var (
	errPrecioRepetido = problema.Nuevo(http.StatusUnprocessableEntity, "precio_repetido",
		"hay dos precios para la misma variante en la misma sucursal: dejá uno solo")
	errPrecioCambio = problema.Nuevo(http.StatusConflict, "precio_cambio",
		"alguien cambió estos precios mientras los mirabas: volvé a revisarlos. No se cambió ninguno")
	errPorcentaje = problema.Nuevo(http.StatusUnprocessableEntity, "porcentaje_invalido", "el porcentaje tiene que estar entre -90 y 1000")
	errMargen     = problema.Nuevo(http.StatusUnprocessableEntity, "margen_invalido", "el margen tiene que estar entre 0 y 95")
	errMuchos     = problema.Nuevo(http.StatusUnprocessableEntity, "demasiados_precios",
		"son más de 5.000 precios: elegí una sucursal, una categoría o menos productos")
)

var cien = decimal.NewFromInt(100)

// lugar es dónde rige un precio.
type lugar struct{ SucursalID, VarianteID uuid.UUID }

// FijarPrecios atiende PUT /v1/precios. O se cambian todos o ninguno.
func (m *Manejador) FijarPrecios(ctx context.Context, req contrato.FijarPreciosRequestObject) (contrato.FijarPreciosResponseObject, error) {
	var respuesta contrato.FijarPrecios200JSONResponse
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		// En orden, para que dos cambios a la vez de los mismos precios se esperen
		// en lugar de trabarse (ADR-0013).
		precios := slices.SortedFunc(slices.Values(req.Body.Precios), func(x, y contrato.PrecioNuevo) int {
			if c := bytes.Compare(x.SucursalId[:], y.SucursalId[:]); c != 0 {
				return c
			}
			return enOrden(x.VarianteId, y.VarianteId)
		})
		for i, p := range precios {
			if i > 0 && p.SucursalId == precios[i-1].SucursalId {
				if p.VarianteId == precios[i-1].VarianteId {
					return errPrecioRepetido
				}
				continue // esta sucursal ya se controló
			}
			if err := a.Operar(ctx, tx, p.SucursalId); err != nil {
				return err
			}
		}
		if err := exigirPreciosVistos(ctx, tx, a, precios); err != nil {
			return err
		}
		cambiados, err := guardarPrecios(ctx, tx, a, precios)
		respuesta.Cambiados = cambiados
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// exigirPreciosVistos bloquea los precios y controla que los que se mandaron con
// su valor anterior sigan siendo esos. Si no, la persona estaría pisando un
// cambio que no vio.
func exigirPreciosVistos(ctx context.Context, tx pgx.Tx, a acceso.Actor, precios []contrato.PrecioNuevo) error {
	pedido := sqlcgen.PreciosParaCambiarParams{NegocioID: a.NegocioID}
	for _, p := range precios {
		pedido.Sucursales = append(pedido.Sucursales, p.SucursalId)
		pedido.Variantes = append(pedido.Variantes, p.VarianteId)
	}
	q := sqlcgen.New(tx)
	filas, err := q.PreciosParaCambiar(ctx, pedido)
	if err != nil {
		return fmt.Errorf("leer los precios: %w", err)
	}
	actuales := make(map[lugar]decimal.Decimal, len(filas))
	for _, f := range filas {
		actuales[lugar{f.SucursalID, f.VarianteID}] = f.Precio
	}

	var cambiaron []uuid.UUID
	for _, p := range precios {
		actual, hay := actuales[lugar{p.SucursalId, p.VarianteId}]
		if p.Anterior != nil && (!hay || !actual.Equal(*p.Anterior)) {
			cambiaron = append(cambiaron, p.VarianteId)
		}
	}
	if len(cambiaron) == 0 {
		return nil
	}
	variantes, err := q.DescripcionesParaPrecios(ctx, sqlcgen.DescripcionesParaPreciosParams{NegocioID: a.NegocioID, Variantes: cambiaron})
	if err != nil {
		return fmt.Errorf("buscar las variantes: %w", err)
	}
	if len(variantes) == 0 {
		return acceso.ErrNoExiste // no tienen precio porque ni siquiera existen
	}
	descripciones := make([]string, 0, len(variantes))
	for _, v := range variantes {
		descripciones = append(descripciones, describir(v.Nombre, v.Valores))
	}
	return errPrecioCambio.ConLista(descripciones)
}

// guardarPrecios crea o pisa precios, y devuelve cuántos quedaron distintos.
func guardarPrecios(ctx context.Context, tx pgx.Tx, a acceso.Actor, precios []contrato.PrecioNuevo) (int, error) {
	p := sqlcgen.GuardarPreciosParams{NegocioID: a.NegocioID}
	for _, n := range precios {
		p.Sucursales = append(p.Sucursales, n.SucursalId)
		p.Variantes = append(p.Variantes, n.VarianteId)
		p.Precios = append(p.Precios, n.Precio)
	}
	cambiados, err := sqlcgen.New(tx).GuardarPrecios(ctx, p)
	return int(cambiados), conflictoDeCatalogo(err, "guardar los precios")
}

// SimularAumento atiende POST /v1/precios/aumento. No cambia nada: para aplicarlo,
// la persona confirma con PUT /v1/precios (RN-23).
func (m *Manejador) SimularAumento(ctx context.Context, req contrato.SimularAumentoRequestObject) (contrato.SimularAumentoResponseObject, error) {
	b := *req.Body
	var respuesta contrato.SimularAumento200JSONResponse
	// Escribir, aunque solo mire: con la cuenta vencida no la podría confirmar.
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		if b.Porcentaje.LessThan(decimal.NewFromInt(-90)) || b.Porcentaje.GreaterThan(decimal.NewFromInt(1000)) {
			return errPorcentaje
		}
		filas, err := preciosParaSimular(ctx, tx, a, filtroDePrecios{b.SucursalId, b.CategoriaId, b.ProductoIds}, false)
		if err != nil {
			return err
		}
		respuesta.Precios = make([]contrato.PrecioSimulado, 0, len(filas))
		for _, f := range filas {
			respuesta.Precios = append(respuesta.Precios, simulado(a, f, precioAumentado(f.Precio, b.Porcentaje, multiplo(b.RedondearA))))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// SugerirPrecios atiende POST /v1/precios/sugeridos. Tampoco cambia nada.
func (m *Manejador) SugerirPrecios(ctx context.Context, req contrato.SugerirPreciosRequestObject) (contrato.SugerirPreciosResponseObject, error) {
	b := *req.Body
	var respuesta contrato.SugerirPrecios200JSONResponse
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Dueno); err != nil {
			return err
		}
		if b.Margen.IsNegative() || b.Margen.GreaterThan(decimal.NewFromInt(95)) {
			return errMargen
		}
		filas, err := preciosParaSimular(ctx, tx, a, filtroDePrecios{b.SucursalId, b.CategoriaId, b.ProductoIds}, true)
		if err != nil {
			return err
		}
		respuesta.Precios = make([]contrato.PrecioSimulado, 0, len(filas))
		for _, f := range filas {
			alicuota := decimal.Zero
			if a.ResponsableInscripto {
				alicuota = f.AlicuotaIva
			}
			respuesta.Precios = append(respuesta.Precios, simulado(a, f, precioSugerido(f.CostoPromedio, b.Margen, alicuota, multiplo(b.RedondearA))))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// filtroDePrecios es qué precios entran en una simulación. Lo que es nil no
// filtra; una lista de productos vacía no deja pasar ninguno.
type filtroDePrecios struct {
	SucursalID  *uuid.UUID
	CategoriaID *uuid.UUID
	Productos   *[]uuid.UUID
}

func preciosParaSimular(ctx context.Context, tx pgx.Tx, a acceso.Actor, f filtroDePrecios, porCosto bool) ([]sqlcgen.PreciosParaSimularRow, error) {
	if err := a.ExigirFuncion(planes.ActualizarPrecios); err != nil {
		return nil, err
	}
	sucursalID, err := a.FiltroSucursal(f.SucursalID)
	if err != nil {
		return nil, err
	}
	if sucursalID != nil {
		if err := a.Operar(ctx, tx, *sucursalID); err != nil {
			return nil, err
		}
	}
	p := sqlcgen.PreciosParaSimularParams{
		NegocioID: a.NegocioID, SucursalID: sucursalID, CategoriaID: f.CategoriaID,
		TodosLosProductos: f.Productos == nil, PorCosto: porCosto, Limite: maxPrecios + 1,
	}
	if f.Productos != nil {
		p.Productos = *f.Productos
	}
	filas, err := sqlcgen.New(tx).PreciosParaSimular(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("buscar los precios: %w", err)
	}
	if len(filas) > maxPrecios {
		return nil, errMuchos
	}
	return filas, nil
}

func simulado(a acceso.Actor, f sqlcgen.PreciosParaSimularRow, nuevo decimal.Decimal) contrato.PrecioSimulado {
	p := contrato.PrecioSimulado{
		SucursalId: f.SucursalID, VarianteId: f.VarianteID, ProductoId: f.ProductoID,
		Descripcion: describir(f.Nombre, f.Valores), Nuevo: nuevo,
	}
	if f.TienePrecio {
		p.Anterior = &f.Precio
	}
	if a.EsDueno() {
		p.CostoPromedio = &f.CostoPromedio
	}
	return p
}

// precioAumentado sube o baja un precio un porcentaje. La cuenta se redondea una
// sola vez, al final.
func precioAumentado(precio, porcentaje, multiplo decimal.Decimal) decimal.Decimal {
	return dividirAlMultiplo(precio.Mul(cien.Add(porcentaje)), cien, multiplo)
}

// precioSugerido es el que deja ese margen: la ganancia como parte del precio de
// venta, no del costo. El precio de lista lleva IVA y el costo de un Responsable
// Inscripto no, así que se le suma la alícuota (RN-32); la de un monotributista
// es 0.
//
//	costo / (1 - margen/100) × (1 + alicuota/100)
func precioSugerido(costo, margen, alicuota, multiplo decimal.Decimal) decimal.Decimal {
	return dividirAlMultiplo(costo.Mul(cien.Add(alicuota)), cien.Sub(margen), multiplo)
}

// dividirAlMultiplo divide y redondea al múltiplo más cercano. La división va
// junta con el redondeo para no redondear dos veces.
func dividirAlMultiplo(valor, divisor, multiplo decimal.Decimal) decimal.Decimal {
	return valor.DivRound(divisor.Mul(multiplo), 0).Mul(multiplo)
}

// multiplo traduce la opción del contrato. Sin redondeo, son los centavos.
func multiplo(r *contrato.Redondeo) decimal.Decimal {
	if r == nil || *r == contrato.RedondeoN0 {
		return decimal.New(1, -2)
	}
	return decimal.NewFromInt(int64(*r))
}
