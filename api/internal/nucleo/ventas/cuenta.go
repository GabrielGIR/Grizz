package ventas

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errPrecioManual  = problema.Nuevo(http.StatusForbidden, "rol_no_permitido", "solo el encargado o el dueño pueden cambiar un precio")
	errDosDescuentos = problema.Nuevo(http.StatusUnprocessableEntity, "dos_descuentos",
		"una línea lleva un solo descuento: la promoción o el precio manual")
	errCantidadCero = problema.Nuevo(http.StatusUnprocessableEntity, "cantidad_invalida", "la cantidad tiene que ser mayor que cero")
	errFraccion     = problema.Nuevo(http.StatusUnprocessableEntity, "cantidad_invalida", "ese producto se vende por unidad: poné una cantidad entera")
	errArchivado    = problema.Nuevo(http.StatusConflict, "articulo_archivado", "ese producto está archivado y no se puede vender")
	errSinPrecio    = problema.Nuevo(http.StatusConflict, "sin_precio", "ese producto todavía no tiene precio en esta sucursal")
)

// cuenta es una venta calculada, registrada o no. La vista previa y el registro
// usan la misma, así que no pueden dar distinto.
type cuenta struct {
	lineas []lineaCuenta
	// promociones son las que rigen hoy en la sucursal.
	promociones []promocion

	// porMedio es la promoción por medio de pago que se aplicó. nil si no se
	// pidió, no está vigente o los pagos no corresponden.
	porMedio *promocion
	subtotal decimal.Decimal
	total    decimal.Decimal
	pagado   decimal.Decimal
}

type lineaCuenta struct {
	pedida   contrato.LineaPedida
	articulo Articulo
	cobro    Cobro
	// promocion es la que se aplicó: nil también si se pidió una que no corresponde.
	promocion *promocion
}

// calcular arma la cuenta de una venta. Solo lee.
//
// Rechaza lo que no se puede vender de ninguna forma. Lo que se puede arreglar
// mientras se arma la venta (falta stock, faltan unidades para la promoción, la
// promoción ya no rige) queda indicado en la cuenta, y decide quien llama.
func (m *Manejador) calcular(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID uuid.UUID, pedidas []contrato.LineaPedida, pagos []contrato.Pago, promocionMedioID *uuid.UUID) (cuenta, error) {
	var c cuenta
	variantes := make([]uuid.UUID, len(pedidas))
	for i, l := range pedidas {
		variantes[i] = l.VarianteId
	}
	articulos, err := m.Inventario.Articulos(ctx, tx, a.NegocioID, sucursalID, variantes)
	if err != nil {
		return c, err
	}
	if c.promociones, err = buscarPromociones(ctx, tx, a, &sucursalID, nil, true); err != nil {
		return c, err
	}

	lineas := make([]Linea, len(pedidas))
	c.lineas = make([]lineaCuenta, len(pedidas))
	for i, l := range pedidas {
		art, existe := articulos[l.VarianteId]
		if err := vendible(a, l, art, existe); err != nil {
			return c, err
		}
		c.lineas[i] = lineaCuenta{pedida: l, articulo: art}
		lineas[i] = Linea{VarianteID: l.VarianteId, Cantidad: l.Cantidad, PrecioLista: *art.Precio}
		if l.PrecioManual != nil {
			lineas[i].Descuento = PrecioManual{*l.PrecioManual}
		}
		if l.PromocionId != nil {
			if p := c.promocion(*l.PromocionId); p != nil && corresponde(*p, art) {
				c.lineas[i].promocion = p
				lineas[i].Descuento = descuento(*p)
			}
		}
	}

	if promocionMedioID != nil {
		if p := c.promocion(*promocionMedioID); p != nil && todoConEseMedio(*p, pagos) {
			c.porMedio = p
		}
	}
	cobros, err := Cobrar(lineas, porcentajeDe(c.porMedio))
	if err != nil {
		return c, err
	}
	for i := range cobros {
		c.lineas[i].cobro = cobros[i]
		c.subtotal = c.subtotal.Add(cobros[i].Importe)
		c.total = c.total.Add(cobros[i].Total())
	}
	for _, p := range pagos {
		c.pagado = c.pagado.Add(p.Monto)
	}
	return c, nil
}

// vendible controla una línea que no depende de las demás.
func vendible(a acceso.Actor, l contrato.LineaPedida, art Articulo, existe bool) error {
	switch {
	case !existe:
		return acceso.ErrNoExiste.ConVariante(l.VarianteId)
	case art.Archivado:
		return errArchivado.ConVariante(l.VarianteId)
	case art.Precio == nil:
		return errSinPrecio.ConVariante(l.VarianteId)
	case !l.Cantidad.IsPositive():
		return errCantidadCero.ConVariante(l.VarianteId)
	case art.PorUnidad && !l.Cantidad.IsInteger():
		return errFraccion.ConVariante(l.VarianteId)
	case l.PrecioManual != nil && a.ExigirRol(acceso.Encargado, acceso.Dueno) != nil:
		return errPrecioManual
	case l.PrecioManual != nil && l.PromocionId != nil:
		return errDosDescuentos.ConVariante(l.VarianteId)
	}
	return nil
}

func (c cuenta) promocion(id uuid.UUID) *promocion {
	for i := range c.promociones {
		if c.promociones[i].ID == id {
			return &c.promociones[i]
		}
	}
	return nil
}

// todoConEseMedio dice si una promoción por medio de pago aplica: solo si la
// venta se paga entera con ese medio (RN-13). Sin pagos todavía, se supone que sí.
func todoConEseMedio(p promocion, pagos []contrato.Pago) bool {
	if p.Tipo != string(contrato.TipoPromocionMedioPago) {
		return false
	}
	for _, pago := range pagos {
		if string(pago.Medio) != *p.MedioPago {
			return false
		}
	}
	return true
}

// cantidades suma cuánto sale de cada variante: la misma puede estar en dos
// líneas, por ejemplo una con descuento y otra sin.
func (c cuenta) cantidades() map[uuid.UUID]decimal.Decimal {
	suma := make(map[uuid.UUID]decimal.Decimal, len(c.lineas))
	for _, l := range c.lineas {
		suma[l.pedida.VarianteId] = suma[l.pedida.VarianteId].Add(l.pedida.Cantidad)
	}
	return suma
}

// precioCobrado es cuánto se pagó por unidad, para el comprobante. En un 2x1 es
// un promedio: lo exacto es el importe de la línea.
func (l lineaCuenta) precioCobrado() decimal.Decimal {
	if l.pedida.PrecioManual != nil {
		return *l.pedida.PrecioManual
	}
	// Sin descuento es el de lista. Hacer la cuenta al revés, desde el importe ya
	// redondeado, daría otro: 0,125 kg a $100,55 son $12,57, o sea $100,56 por kilo.
	if l.promocion == nil || l.cobro.FaltanUnidades {
		return *l.articulo.Precio
	}
	return l.cobro.Importe.Div(l.pedida.Cantidad).Round(2)
}
