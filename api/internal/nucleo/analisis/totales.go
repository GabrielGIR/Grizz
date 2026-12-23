package analisis

import (
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
)

var cien = decimal.NewFromInt(100)

// totales es lo que se suma de un mes, un producto o una categoría. Se redondea
// recién al mostrarlo, para no acumular un error por cada sumando.
type totales struct {
	ventas       decimal.Decimal
	devoluciones decimal.Decimal
	costo        decimal.Decimal // ya descontado el de lo devuelto
	gastos       decimal.Decimal
}

func (t totales) mas(o totales) totales {
	return totales{
		ventas:       t.ventas.Add(o.ventas),
		devoluciones: t.devoluciones.Add(o.devoluciones),
		costo:        t.costo.Add(o.costo),
		gastos:       t.gastos.Add(o.gastos),
	}
}

// resumen hace la cuenta de RN-19 con los montos ya redondeados: así, quien la
// repite con lo que ve en pantalla llega a la misma ganancia.
func (t totales) resumen() contrato.Resumen {
	r := contrato.Resumen{
		Ventas:       aCentavos(t.ventas),
		Devoluciones: aCentavos(t.devoluciones),
		Costo:        aCentavos(t.costo),
		Gastos:       aCentavos(t.gastos),
	}
	netas := r.Ventas.Sub(r.Devoluciones)
	r.Ganancia = netas.Sub(r.Costo).Sub(r.Gastos)
	r.Margen = margen(r.Ganancia, netas)
	return r
}

// fila es la ganancia bruta de un producto o de una categoría.
func (t totales) fila(id contrato.Id, nombre string) contrato.FilaMargen {
	f := contrato.FilaMargen{
		Id:     id,
		Nombre: nombre,
		Ventas: aCentavos(t.ventas.Sub(t.devoluciones)),
		Costo:  aCentavos(t.costo),
	}
	f.Ganancia = f.Ventas.Sub(f.Costo)
	f.Margen = margen(f.Ganancia, f.Ventas)
	return f
}

// margen es qué parte de las ventas quedó, en por ciento. Sin ventas no hay margen.
func margen(ganancia, ventas decimal.Decimal) *decimal.Decimal {
	if !ventas.IsPositive() {
		return nil
	}
	m := ganancia.Mul(cien).DivRound(ventas, 1)
	return &m
}

// aCentavos redondea en dos pasos porque una tasa, como 1/900, tiene un error en
// el último decimal: 1,005 dólares llegan como 1,00499999 y, redondeados de una
// vez, perderían un centavo.
func aCentavos(d decimal.Decimal) decimal.Decimal { return d.Round(8).Round(2) }
