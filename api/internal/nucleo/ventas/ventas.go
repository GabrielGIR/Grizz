package ventas

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/ventas/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/pagina"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// Manejador atiende las rutas de ventas, devoluciones y promociones.
type Manejador struct {
	Acceso     *acceso.Guardia
	Inventario Inventario
}

var (
	errPromocionNoRige = problema.Nuevo(http.StatusUnprocessableEntity, "promocion_no_corresponde",
		"esa promoción ya no rige o no corresponde a ese producto: sacala o elegí otra")
	errMedioNoCorresponde = problema.Nuevo(http.StatusUnprocessableEntity, "promocion_no_corresponde",
		"el descuento por medio de pago necesita que toda la venta se pague con ese medio")
	errTotalCambio = problema.Nuevo(http.StatusConflict, "total_cambio",
		"cambió el precio de algún producto: revisá el total y volvé a cobrar")
	errPagosNoSuman = problema.Nuevo(http.StatusUnprocessableEntity, "pagos_no_suman", "los pagos no suman el total de la venta")
	errNumero       = problema.Nuevo(http.StatusUnprocessableEntity, "numero_invalido", "escribí el número como 0001-00000318, o solo 318")

	errMesCerrado = problema.Nuevo(http.StatusConflict, "mes_cerrado",
		"la venta es de un mes que ya terminó: en lugar de anularla, registrá una devolución")
	errConDevoluciones = problema.Nuevo(http.StatusConflict, "con_devoluciones",
		"la venta ya tiene devoluciones: en lugar de anularla, registrá la devolución del resto")
)

// PrevisualizarVenta atiende POST /v1/ventas/vista-previa.
func (m *Manejador) PrevisualizarVenta(ctx context.Context, r contrato.PrevisualizarVentaRequestObject) (contrato.PrevisualizarVentaResponseObject, error) {
	respuesta := contrato.PrevisualizarVenta200JSONResponse{
		Lineas: []contrato.VistaPreviaLinea{}, PromocionesMedio: []uuid.UUID{},
	}
	// Con Escribir: en solo lectura no se puede vender, así que tampoco armar
	// una venta que va a terminar rechazada.
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.Operar(ctx, tx, r.Body.SucursalId); err != nil {
			return err
		}
		c, err := m.calcular(ctx, tx, a, r.Body.SucursalId, r.Body.Lineas, r.Body.Pagos, r.Body.PromocionMedioId)
		if err != nil {
			return err
		}
		salen := c.cantidades()
		for _, l := range c.lineas {
			vista := contrato.VistaPreviaLinea{
				VarianteId: l.pedida.VarianteId, Cantidad: l.pedida.Cantidad,
				PrecioLista: *l.articulo.Precio, PrecioCobrado: l.precioCobrado(),
				Promociones: []uuid.UUID{}, PromocionIncompleta: l.cobro.FaltanUnidades,
				Importe: l.cobro.Importe, DescuentoMedioPago: l.cobro.DescuentoMedio, Total: l.cobro.Total(),
				Stock: l.articulo.Stock, Alcanza: l.articulo.Stock.GreaterThanOrEqual(salen[l.pedida.VarianteId]),
			}
			if l.promocion != nil {
				vista.PromocionId = &l.promocion.ID
			}
			for _, p := range c.promociones {
				if corresponde(p, l.articulo) {
					vista.Promociones = append(vista.Promociones, p.ID)
				}
			}
			respuesta.Lineas = append(respuesta.Lineas, vista)
		}
		for _, p := range c.promociones {
			if p.Tipo == string(contrato.TipoPromocionMedioPago) {
				respuesta.PromocionesMedio = append(respuesta.PromocionesMedio, p.ID)
			}
		}
		respuesta.PromocionMedioAplica = c.porMedio != nil
		respuesta.Subtotal, respuesta.Total = c.subtotal, c.total
		respuesta.DescuentoMedioPago = c.subtotal.Sub(c.total)
		respuesta.Pagado, respuesta.Falta = c.pagado, c.total.Sub(c.pagado)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// RegistrarVenta atiende POST /v1/ventas (CU-12).
func (m *Manejador) RegistrarVenta(ctx context.Context, r contrato.RegistrarVentaRequestObject) (contrato.RegistrarVentaResponseObject, error) {
	v, nueva, err := acceso.CrearDocumento(ctx, m.Acceso, r.Params.XNegocioId, r.Body.Id, r.Body, acceso.Documento[contrato.Venta]{
		Hash: func(ctx context.Context, tx pgx.Tx) ([]byte, error) {
			return sqlcgen.New(tx).HashDeVenta(ctx, sqlcgen.HashDeVentaParams{NegocioID: r.Params.XNegocioId, ID: r.Body.Id})
		},
		Crear: func(ctx context.Context, tx pgx.Tx, a acceso.Actor, hash []byte) error {
			return m.registrar(ctx, tx, a, *r.Body, hash)
		},
		Leer: func(ctx context.Context, tx pgx.Tx, a acceso.Actor) (contrato.Venta, error) {
			return leerVenta(ctx, tx, a, r.Body.Id)
		},
	})
	if err != nil {
		return nil, err
	}
	if nueva {
		return contrato.RegistrarVenta201JSONResponse(v), nil
	}
	return contrato.RegistrarVenta200JSONResponse(v), nil
}

// registrar guarda una venta. El orden importa (ADR-0026): primero lo que solo
// lee, después el número y la cabecera, y recién ahí el stock.
func (m *Manejador) registrar(ctx context.Context, tx pgx.Tx, a acceso.Actor, v contrato.VentaNueva, hash []byte) error {
	if err := a.Operar(ctx, tx, v.SucursalId); err != nil {
		return err
	}
	c, err := m.calcular(ctx, tx, a, v.SucursalId, v.Lineas, v.Pagos, v.PromocionMedioId)
	if err != nil {
		return err
	}
	if err := c.sePuedeCobrar(v); err != nil {
		return err
	}

	numero, err := a.SiguienteNumero(ctx, tx, v.SucursalId, "venta")
	if err != nil {
		return err
	}
	q := sqlcgen.New(tx)
	creadas, err := q.CrearVenta(ctx, sqlcgen.CrearVentaParams{
		ID: v.Id, NegocioID: a.NegocioID, SucursalID: v.SucursalId, Numero: numero,
		Subtotal: c.subtotal, DescuentoMedioPago: c.subtotal.Sub(c.total), Total: c.total,
		PromocionMedioID: v.PromocionMedioId, HashPedido: hash, CreadoPor: a.UsuarioID,
	})
	if err != nil {
		return fmt.Errorf("guardar la venta: %w", err)
	}
	if creadas == 0 {
		return acceso.ErrRepetido
	}

	costos, err := m.Inventario.Descontar(ctx, tx, a, v.SucursalId, v.Id, c.cantidades())
	if err != nil {
		return err
	}
	if err := guardarLineas(ctx, q, a, v.Id, c, costos); err != nil {
		return err
	}
	return guardarPagos(ctx, q, a, v)
}

// sePuedeCobrar rechaza lo que la vista previa solo avisa.
func (c cuenta) sePuedeCobrar(v contrato.VentaNueva) error {
	for _, l := range c.lineas {
		if l.pedida.PromocionId != nil && l.promocion == nil {
			return errPromocionNoRige.ConVariante(l.pedida.VarianteId)
		}
		if l.cobro.FaltanUnidades {
			return ErrPromocionNoAlcanza.ConVariante(l.pedida.VarianteId)
		}
	}
	if v.PromocionMedioId != nil && c.porMedio == nil {
		if p := c.promocion(*v.PromocionMedioId); p != nil && p.Tipo == string(contrato.TipoPromocionMedioPago) {
			return errMedioNoCorresponde
		}
		return errPromocionNoRige
	}
	// Va antes que los pagos: si cambió un precio, los pagos tampoco suman, y lo
	// que hay que contarle a la persona es lo del precio.
	if !c.total.Equal(v.Total) {
		return errTotalCambio
	}
	if !c.total.Equal(c.pagado) {
		return errPagosNoSuman
	}
	return nil
}

func guardarLineas(ctx context.Context, q *sqlcgen.Queries, a acceso.Actor, ventaID uuid.UUID, c cuenta, costos map[uuid.UUID]decimal.Decimal) error {
	filas := make([]sqlcgen.CrearVentaLineaParams, len(c.lineas))
	for i, l := range c.lineas {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generar el ID: %w", err)
		}
		filas[i] = sqlcgen.CrearVentaLineaParams{
			ID: id, NegocioID: a.NegocioID, VentaID: ventaID, Orden: int32(i + 1),
			VarianteID: l.pedida.VarianteId, ProductoID: l.articulo.ProductoID, CategoriaID: l.articulo.CategoriaID,
			Descripcion: l.articulo.Descripcion, Cantidad: l.pedida.Cantidad,
			PrecioLista: *l.articulo.Precio, PrecioCobrado: l.precioCobrado(),
			Importe: l.cobro.Importe, DescuentoMedioPago: l.cobro.DescuentoMedio, Total: l.cobro.Total(),
			CostoUnitario: costos[l.pedida.VarianteId],
		}
		if l.promocion != nil {
			filas[i].PromocionID = &l.promocion.ID
		}
		// Para un monotributista el IVA es parte del precio: queda en 0 y así la
		// cuenta de la ganancia es la misma para los dos (RN-32).
		if a.ResponsableInscripto {
			filas[i].AlicuotaIva = l.articulo.AlicuotaIVA
		}
	}
	if err := enviar(q.CrearVentaLinea(ctx, filas)); err != nil {
		return fmt.Errorf("guardar las líneas: %w", err)
	}
	return nil
}

// guardarPagos junta los del mismo medio: dos pagos en efectivo son uno.
func guardarPagos(ctx context.Context, q *sqlcgen.Queries, a acceso.Actor, v contrato.VentaNueva) error {
	porMedio := map[contrato.MedioPago]decimal.Decimal{}
	for _, p := range v.Pagos {
		porMedio[p.Medio] = porMedio[p.Medio].Add(p.Monto)
	}
	var filas []sqlcgen.CrearVentaPagoParams
	for medio, monto := range porMedio {
		if monto.IsPositive() { // una venta con todo bonificado se paga con cero
			filas = append(filas, sqlcgen.CrearVentaPagoParams{NegocioID: a.NegocioID, VentaID: v.Id, Medio: string(medio), Monto: monto})
		}
	}
	if err := enviar(q.CrearVentaPago(ctx, filas)); err != nil {
		return fmt.Errorf("guardar los pagos: %w", err)
	}
	return nil
}

// enviar manda un lote de INSERT en un solo viaje a la base y devuelve los
// errores que haya.
func enviar(lote interface{ Exec(func(int, error)) }) error {
	var errs error
	lote.Exec(func(_ int, err error) { errs = errors.Join(errs, err) })
	return errs
}

// VerVenta atiende GET /v1/ventas/{id} (CU-16).
func (m *Manejador) VerVenta(ctx context.Context, r contrato.VerVentaRequestObject) (contrato.VerVentaResponseObject, error) {
	var respuesta contrato.VerVenta200JSONResponse
	err := m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		v, err := leerVenta(ctx, tx, a, r.Id)
		respuesta = contrato.VerVenta200JSONResponse(v)
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// leerVenta arma una venta completa. Los costos los agrega solo para el dueño.
func leerVenta(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Venta, error) {
	q := sqlcgen.New(tx)
	v, err := q.VerVenta(ctx, sqlcgen.VerVentaParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Venta{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Venta{}, fmt.Errorf("buscar la venta: %w", err)
	}
	if err := a.ExigirSucursal(v.SucursalID); err != nil {
		return contrato.Venta{}, err
	}
	lineas, err := q.LineasDeVenta(ctx, sqlcgen.LineasDeVentaParams{NegocioID: a.NegocioID, VentaID: id})
	if err != nil {
		return contrato.Venta{}, fmt.Errorf("buscar las líneas: %w", err)
	}
	pagos, err := q.PagosDeVenta(ctx, sqlcgen.PagosDeVentaParams{NegocioID: a.NegocioID, VentaID: id})
	if err != nil {
		return contrato.Venta{}, fmt.Errorf("buscar los pagos: %w", err)
	}
	devoluciones, err := q.DevolucionesDeVenta(ctx, sqlcgen.DevolucionesDeVentaParams{NegocioID: a.NegocioID, VentaID: id})
	if err != nil {
		return contrato.Venta{}, fmt.Errorf("buscar las devoluciones: %w", err)
	}

	_, finDeMes := a.LimitesDelMes(v.CreadoEn)
	venta := contrato.Venta{
		Id: v.ID, Numero: acceso.Comprobante(v.SucursalNumero, v.Numero), Negocio: a.NombreNegocio,
		Sucursal: contrato.Referencia{Id: v.SucursalID, Nombre: v.Sucursal}, Vendedor: v.Vendedor, CreadoEn: v.CreadoEn,
		Lineas: make([]contrato.VentaLinea, len(lineas)), Pagos: make([]contrato.Pago, len(pagos)),
		Devoluciones:   make([]contrato.Devolucion, len(devoluciones)),
		PromocionMedio: v.PromocionMedio, Subtotal: v.Subtotal, DescuentoMedioPago: v.DescuentoMedioPago, Total: v.Total,
		AnuladoEn: v.AnuladoEn, MotivoAnulacion: v.MotivoAnulacion,
		SePuedeAnular: v.AnuladoEn == nil && len(devoluciones) == 0 && a.Ahora.Before(finDeMes),
	}
	for i, l := range lineas {
		venta.Lineas[i] = contrato.VentaLinea{
			Id: l.ID, VarianteId: l.VarianteID, Descripcion: l.Descripcion, Cantidad: l.Cantidad, Devuelto: l.Devuelto,
			PrecioLista: l.PrecioLista, PrecioCobrado: l.PrecioCobrado, Promocion: l.Promocion,
			Importe: l.Importe, DescuentoMedioPago: l.DescuentoMedioPago, Total: l.Total,
		}
		if a.EsDueno() {
			venta.Lineas[i].CostoUnitario = &l.CostoUnitario
		}
	}
	for i, p := range pagos {
		venta.Pagos[i] = contrato.Pago{Medio: contrato.MedioPago(p.Medio), Monto: p.Monto}
	}
	for i, d := range devoluciones {
		venta.Devoluciones[i] = contrato.Devolucion{
			Id: d.ID, Numero: acceso.Comprobante(d.SucursalNumero, d.Numero), MedioReintegro: contrato.MedioPago(d.MedioReintegro),
			Total: d.Total, Usuario: d.Usuario, CreadoEn: d.CreadoEn,
		}
	}
	return venta, nil
}

// ListarVentas atiende GET /v1/ventas.
func (m *Manejador) ListarVentas(ctx context.Context, r contrato.ListarVentasRequestObject) (contrato.ListarVentasResponseObject, error) {
	limite := pagina.Limite(r.Params.Limite)
	filtro := sqlcgen.ListarVentasParams{NegocioID: r.Params.XNegocioId, Limite: int32(limite + 1)}
	var err error
	if filtro.CursorFecha, filtro.CursorID, err = pagina.LeerPorFecha(r.Params.Despues); err != nil {
		return nil, err
	}
	if r.Params.Numero != nil {
		if filtro.SucursalNumero, filtro.Numero, err = leerNumero(*r.Params.Numero); err != nil {
			return nil, err
		}
	}

	var filas []sqlcgen.ListarVentasRow
	err = m.Acceso.Leer(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) (err error) {
		if filtro.SucursalID, err = a.FiltroSucursal(r.Params.SucursalId); err != nil {
			return err
		}
		if r.Params.Fecha != nil {
			desde, hasta := a.LimitesDelDia(r.Params.Fecha.Time)
			filtro.Desde, filtro.Hasta = &desde, &hasta
		}
		if filas, err = sqlcgen.New(tx).ListarVentas(ctx, filtro); err != nil {
			return fmt.Errorf("listar las ventas: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	filas, siguiente := pagina.Cortar(filas, limite, func(f sqlcgen.ListarVentasRow) pagina.Cursor {
		return pagina.PorFecha(f.CreadoEn, f.ID)
	})
	respuesta := contrato.ListarVentas200JSONResponse{Items: make([]contrato.VentaResumen, len(filas)), Siguiente: siguiente}
	for i, f := range filas {
		medios := make([]contrato.MedioPago, len(f.Medios))
		for j, medio := range f.Medios {
			medios[j] = contrato.MedioPago(medio)
		}
		respuesta.Items[i] = contrato.VentaResumen{
			Id: f.ID, Numero: acceso.Comprobante(f.SucursalNumero, f.Numero),
			Sucursal: contrato.Referencia{Id: f.SucursalID, Nombre: f.Sucursal}, Vendedor: f.Vendedor, CreadoEn: f.CreadoEn,
			Total: f.Total, Devuelto: f.Devuelto, Medios: medios, AnuladoEn: f.AnuladoEn,
		}
	}
	return respuesta, nil
}

// leerNumero entiende "0001-00000318", "1-318" y "318".
func leerNumero(texto string) (sucursal *int32, numero *int64, err error) {
	antes, despues, conSucursal := strings.Cut(strings.TrimSpace(texto), "-")
	if conSucursal {
		s, err := strconv.ParseInt(antes, 10, 32)
		if err != nil {
			return nil, nil, errNumero
		}
		s32 := int32(s)
		sucursal = &s32
	} else {
		despues = antes
	}
	n, err := strconv.ParseInt(despues, 10, 64)
	if err != nil {
		return nil, nil, errNumero
	}
	return sucursal, &n, nil
}

// AnularVenta atiende POST /v1/ventas/{id}/anular (CU-14).
func (m *Manejador) AnularVenta(ctx context.Context, r contrato.AnularVentaRequestObject) (contrato.AnularVentaResponseObject, error) {
	var respuesta contrato.AnularVenta200JSONResponse
	err := m.Acceso.Escribir(ctx, r.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		if err := m.anular(ctx, tx, a, r.Id, strings.TrimSpace(r.Body.Motivo)); err != nil {
			return err
		}
		v, err := leerVenta(ctx, tx, a, r.Id)
		respuesta = contrato.AnularVenta200JSONResponse(v)
		return err
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

func (m *Manejador) anular(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID, motivo string) error {
	v, err := bloquear(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if v.AnuladoEn != nil {
		return nil // ya estaba: se devuelve como quedó
	}
	if err := a.Operar(ctx, tx, v.SucursalID); err != nil {
		return err
	}
	if _, finDeMes := a.LimitesDelMes(v.CreadoEn); !a.Ahora.Before(finDeMes) {
		return errMesCerrado
	}
	q := sqlcgen.New(tx)
	conDevoluciones, err := q.TieneDevoluciones(ctx, sqlcgen.TieneDevolucionesParams{NegocioID: a.NegocioID, VentaID: id})
	if err != nil {
		return fmt.Errorf("buscar devoluciones: %w", err)
	}
	if conDevoluciones {
		return errConDevoluciones
	}

	err = q.AnularVenta(ctx, sqlcgen.AnularVentaParams{NegocioID: a.NegocioID, ID: id, AnuladoPor: &a.UsuarioID, MotivoAnulacion: &motivo})
	if err != nil {
		return fmt.Errorf("anular la venta: %w", err)
	}
	lineas, err := q.LineasDeVenta(ctx, sqlcgen.LineasDeVentaParams{NegocioID: a.NegocioID, VentaID: id})
	if err != nil {
		return fmt.Errorf("buscar las líneas: %w", err)
	}
	entradas := make([]Entrada, len(lineas))
	for i, l := range lineas {
		entradas[i] = Entrada{VarianteID: l.VarianteID, Cantidad: l.Cantidad, CostoUnitario: l.CostoUnitario}
	}
	return m.Inventario.Reingresar(ctx, tx, a, v.SucursalID, id, AnulacionVenta, entradas)
}

// bloquear toma una venta para cambiarla, si es de la sucursal de la persona.
func bloquear(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (sqlcgen.BloquearVentaRow, error) {
	v, err := sqlcgen.New(tx).BloquearVenta(ctx, sqlcgen.BloquearVentaParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return v, acceso.ErrNoExiste
	}
	if err != nil {
		return v, fmt.Errorf("buscar la venta: %w", err)
	}
	return v, a.ExigirSucursal(v.SucursalID)
}
