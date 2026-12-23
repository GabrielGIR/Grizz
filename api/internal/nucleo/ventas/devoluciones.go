package ventas

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/ventas/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errVentaAnulada  = problema.Nuevo(http.StatusConflict, "venta_anulada", "la venta está anulada: no hay nada para devolver")
	errDevuelveDeMas = problema.Nuevo(http.StatusConflict, "devuelve_de_mas", "no se puede devolver más de lo que queda de esa línea")
	errLineaRepetida = problema.Nuevo(http.StatusUnprocessableEntity, "linea_repetida", "la misma línea está dos veces: sumá las cantidades")
)

// RegistrarDevolucion atiende POST /v1/ventas/{id}/devoluciones (CU-15).
func (m *Manejador) RegistrarDevolucion(ctx context.Context, r contrato.RegistrarDevolucionRequestObject) (contrato.RegistrarDevolucionResponseObject, error) {
	// La venta va en la ruta, pero es parte del pedido: el mismo ID para otra
	// venta es otra devolución.
	pedido := struct {
		VentaID    uuid.UUID
		Devolucion contrato.DevolucionNueva
	}{r.Id, *r.Body}

	v, nueva, err := acceso.CrearDocumento(ctx, m.Acceso, r.Params.XNegocioId, r.Body.Id, pedido, acceso.Documento[contrato.Venta]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDeDevolucion(ctx, sqlcgen.HashDeDevolucionParams{NegocioID: r.Params.XNegocioId, ID: r.Body.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			return m.devolver(ctx, tx, a, r.Id, *r.Body, hash)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.Venta, error) {
			return leerVenta(ctx, tx, a, r.Id)
		},
	})
	if err != nil {
		return nil, err
	}
	if nueva {
		return contrato.RegistrarDevolucion201JSONResponse(v), nil
	}
	return contrato.RegistrarDevolucion200JSONResponse(v), nil
}

func (m *Manejador) devolver(ctx context.Context, tx pgx.Tx, a acceso.Actor, ventaID uuid.UUID, d contrato.DevolucionNueva, hash []byte) error {
	if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
		return err
	}
	v, err := bloquear(ctx, tx, a, ventaID)
	if err != nil {
		return err
	}
	if v.AnuladoEn != nil {
		return errVentaAnulada
	}
	if err := a.Operar(ctx, tx, v.SucursalID); err != nil {
		return err
	}
	// Con la venta bloqueada, lo ya devuelto no puede cambiar hasta el final.
	q := sqlcgen.New(tx)
	vendidas, err := q.LineasDeVenta(ctx, sqlcgen.LineasDeVentaParams{NegocioID: a.NegocioID, VentaID: ventaID})
	if err != nil {
		return fmt.Errorf("buscar las líneas: %w", err)
	}
	devueltas, err := m.revisarDevolucion(ctx, tx, a, v.SucursalID, vendidas, d.Lineas)
	if err != nil {
		return err
	}

	total := decimal.Zero
	filas := make([]sqlcgen.CrearDevolucionLineaParams, len(devueltas))
	entradas := make([]Entrada, len(devueltas))
	for i, l := range devueltas {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generar el ID: %w", err)
		}
		monto := reintegro(l.vendida, l.cantidad)
		total = total.Add(monto)
		filas[i] = sqlcgen.CrearDevolucionLineaParams{
			ID: id, NegocioID: a.NegocioID, DevolucionID: d.Id, VentaLineaID: l.vendida.ID, Cantidad: l.cantidad, Monto: monto,
		}
		entradas[i] = Entrada{VarianteID: l.vendida.VarianteID, Cantidad: l.cantidad, CostoUnitario: l.vendida.CostoUnitario}
	}

	numero, err := a.SiguienteNumero(ctx, tx, v.SucursalID, "devolucion")
	if err != nil {
		return err
	}
	creadas, err := q.CrearDevolucion(ctx, sqlcgen.CrearDevolucionParams{
		ID: d.Id, NegocioID: a.NegocioID, SucursalID: v.SucursalID, VentaID: ventaID, Numero: numero,
		MedioReintegro: string(d.MedioReintegro), Total: total, HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("guardar la devolución: %w", err)
	}
	if creadas == 0 {
		return acceso.ErrRepetido
	}
	if err := enviar(q.CrearDevolucionLinea(ctx, filas)); err != nil {
		return fmt.Errorf("guardar las líneas de la devolución: %w", err)
	}
	return m.Inventario.Reingresar(ctx, tx, a, v.SucursalID, d.Id, Devolucion, entradas)
}

type lineaDevuelta struct {
	vendida  sqlcgen.LineasDeVentaRow
	cantidad decimal.Decimal
}

// revisarDevolucion junta lo pedido con lo vendido y controla las cantidades.
func (m *Manejador) revisarDevolucion(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID uuid.UUID, vendidas []sqlcgen.LineasDeVentaRow, pedidas []contrato.DevolucionLineaNueva) ([]lineaDevuelta, error) {
	porID := make(map[uuid.UUID]sqlcgen.LineasDeVentaRow, len(vendidas))
	variantes := make([]uuid.UUID, len(vendidas))
	for i, l := range vendidas {
		porID[l.ID] = l
		variantes[i] = l.VarianteID
	}
	articulos, err := m.Inventario.Articulos(ctx, tx, a.NegocioID, sucursalID, variantes)
	if err != nil {
		return nil, err
	}

	vistas := map[uuid.UUID]bool{}
	devueltas := make([]lineaDevuelta, len(pedidas))
	for i, p := range pedidas {
		l, existe := porID[p.VentaLineaId]
		switch {
		case !existe:
			return nil, acceso.ErrNoExiste.ConDetalle("esa línea no es de esta venta")
		case vistas[l.ID]:
			return nil, errLineaRepetida
		case !p.Cantidad.IsPositive():
			return nil, errCantidadCero.ConVariante(l.VarianteID)
		case articulos[l.VarianteID].PorUnidad && !p.Cantidad.IsInteger():
			return nil, errFraccion.ConVariante(l.VarianteID)
		case p.Cantidad.GreaterThan(l.Cantidad.Sub(l.Devuelto)):
			return nil, errDevuelveDeMas.ConVariante(l.VarianteID)
		}
		vistas[l.ID] = true
		devueltas[i] = lineaDevuelta{l, p.Cantidad}
	}
	return devueltas, nil
}

// reintegro es cuánta plata se devuelve: lo que se cobró por esa cantidad. La
// devolución que completa la línea se lleva lo que falta, para que entre todas
// sumen justo lo cobrado (RN-16).
func reintegro(l sqlcgen.LineasDeVentaRow, cantidad decimal.Decimal) decimal.Decimal {
	falta := l.Total.Sub(l.Reintegrado)
	if cantidad.Equal(l.Cantidad.Sub(l.Devuelto)) {
		return falta
	}
	return decimal.Min(falta, l.Total.Mul(cantidad).Div(l.Cantidad).Round(2))
}
