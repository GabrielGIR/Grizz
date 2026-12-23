// Package ventas tiene las reglas de una venta. Por ahora, el cálculo del total:
// son cuentas, no toca la base.
package ventas

import (
	"cmp"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// Linea es un producto de la venta, con el precio de lista de la sucursal.
type Linea struct {
	VarianteID  uuid.UUID
	Cantidad    decimal.Decimal
	PrecioLista decimal.Decimal
	// Descuento es uno solo o ninguno (RN-14). Que sea un campo y no una lista
	// hace imposible acumular dos.
	Descuento Descuento
}

// Descuento es PrecioManual, Porcentaje o Cantidad.
type Descuento interface{ esDescuento() }

// PrecioManual reemplaza el precio de lista. Solo encargado o dueño (RN-12);
// eso lo controla quien arma la línea.
type PrecioManual struct{ Precio decimal.Decimal }

// Porcentaje es una promoción de tanto por ciento.
type Porcentaje struct{ Valor decimal.Decimal }

// Cantidad es una promoción de "llevá N, pagá M".
type Cantidad struct {
	PromocionID uuid.UUID
	Lleva, Paga int64
	// Combina junta las variantes: un talle S y uno M cuentan para el mismo 2x1.
	Combina bool
	// GratisMayorPrecio regala las unidades más caras en lugar de las más
	// baratas. Lo elige quien crea la promoción (RN-13).
	GratisMayorPrecio bool
}

func (PrecioManual) esDescuento() {}
func (Porcentaje) esDescuento()   {}
func (Cantidad) esDescuento()     {}

var (
	// ErrPromocionNoAlcanza: se eligió un "llevá N" con menos de N unidades. Se
	// rechaza en lugar de cobrar el precio de lista, para que el vendedor se
	// entere de que falta una (RN-13).
	ErrPromocionNoAlcanza = problema.Nuevo(http.StatusUnprocessableEntity, "promocion_no_alcanza",
		"no hay unidades suficientes para la promoción: agregá las que faltan o sacala")
	errDatosInvalidos = errors.New("cantidades, precios o porcentajes fuera de rango")
)

var cien = decimal.NewFromInt(100)

// Totales calcula cuánto se cobra por cada línea, en el mismo orden. La suma es
// el total de la venta, exacta al centavo.
//
// porMedioDePago es el tanto por ciento de descuento por pagar con cierto medio,
// o cero. Se aplica solo a las líneas sin otro descuento (RN-15).
func Totales(lineas []Linea, porMedioDePago decimal.Decimal) ([]decimal.Decimal, error) {
	if !esPorcentaje(porMedioDePago) {
		return nil, errDatosInvalidos
	}
	for _, l := range lineas {
		if !valida(l) {
			return nil, errDatosInvalidos
		}
	}
	gratis, err := unidadesGratis(lineas)
	if err != nil {
		return nil, err
	}

	totales := make([]decimal.Decimal, len(lineas))
	for i, l := range lineas {
		switch d := l.Descuento.(type) {
		case PrecioManual:
			totales[i] = l.Cantidad.Mul(d.Precio).Round(2)
		case Porcentaje:
			bruto := l.Cantidad.Mul(l.PrecioLista).Round(2)
			totales[i] = bruto.Sub(porciento(bruto, d.Valor))
		default: // sin descuento, o de cantidad (sin descuento, gratis es 0)
			totales[i] = l.Cantidad.Sub(gratis[i]).Mul(l.PrecioLista).Round(2)
		}
	}
	repartir(lineas, totales, porMedioDePago)
	return totales, nil
}

// repartir descuenta el porcentaje por medio de pago entre las líneas que no
// tienen otro descuento, en proporción a su monto.
//
// Redondear cada línea por su cuenta no suma el descuento exacto. Acá cada una
// recibe la diferencia entre lo acumulado con ella y sin ella: la suma da justo,
// y ninguna línea se aleja más de un centavo de lo que le toca.
func repartir(lineas []Linea, totales []decimal.Decimal, pct decimal.Decimal) {
	acumulado, repartido := decimal.Zero, decimal.Zero
	for i, l := range lineas {
		if l.Descuento != nil {
			continue
		}
		acumulado = acumulado.Add(totales[i])
		hastaAca := porciento(acumulado, pct)
		totales[i] = totales[i].Sub(hastaAca.Sub(repartido))
		repartido = hastaAca
	}
}

// unidadesGratis dice cuántas unidades de cada línea no se cobran por las
// promociones de cantidad.
func unidadesGratis(lineas []Linea) ([]decimal.Decimal, error) {
	type grupo struct {
		promocion Cantidad
		variante  uuid.UUID // vacío si la promoción combina variantes
	}
	grupos := map[grupo][]int{} // índices de las líneas que cuentan juntas
	for i, l := range lineas {
		if promo, ok := l.Descuento.(Cantidad); ok {
			g := grupo{promocion: promo}
			if !promo.Combina {
				g.variante = l.VarianteID
			}
			grupos[g] = append(grupos[g], i)
		}
	}

	gratis := make([]decimal.Decimal, len(lineas))
	for g, indices := range grupos {
		unidades := decimal.Zero
		for _, i := range indices {
			unidades = unidades.Add(lineas[i].Cantidad)
		}
		veces := unidades.Div(decimal.NewFromInt(g.promocion.Lleva)).Floor()
		if veces.IsZero() {
			return nil, ErrPromocionNoAlcanza
		}
		faltan := veces.Mul(decimal.NewFromInt(g.promocion.Lleva - g.promocion.Paga))

		slices.SortStableFunc(indices, func(a, b int) int {
			orden := lineas[a].PrecioLista.Cmp(lineas[b].PrecioLista)
			if g.promocion.GratisMayorPrecio {
				orden = -orden
			}
			// Con el mismo precio, por variante: el resultado no puede depender
			// del orden en que se cargó la venta.
			return cmp.Or(orden, slices.Compare(lineas[a].VarianteID[:], lineas[b].VarianteID[:]))
		})
		for _, i := range indices {
			gratis[i] = decimal.Min(faltan, lineas[i].Cantidad)
			faltan = faltan.Sub(gratis[i])
		}
	}
	return gratis, nil
}

func valida(l Linea) bool {
	if !l.Cantidad.IsPositive() || l.PrecioLista.IsNegative() {
		return false
	}
	switch d := l.Descuento.(type) {
	case PrecioManual:
		return !d.Precio.IsNegative()
	case Porcentaje:
		return esPorcentaje(d.Valor)
	case Cantidad:
		return d.Paga >= 1 && d.Lleva > d.Paga
	}
	return true
}

func esPorcentaje(d decimal.Decimal) bool { return !d.IsNegative() && d.LessThanOrEqual(cien) }

func porciento(monto, pct decimal.Decimal) decimal.Decimal {
	return monto.Mul(pct).Div(cien).Round(2)
}
