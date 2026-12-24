package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
)

const (
	zonaDelNegocio   = "America/Argentina/Buenos_Aires"
	nombreDelNegocio = "Repuestos La Curva"
	mesesDeHistoria  = 5
)

// planilla es la que importaría la dueña el primer día: producto, categoría,
// unidad, talle, color, SKU, código de barras, precio, costo y cantidad.
const planilla = `producto;categoria;unidad;descripcion;atributo1;valor1;atributo2;valor2;sku;codigo_barras;precio;costo;cantidad
Casco integral;Cascos;unidad;Homologado, con visor antirrayas;Talle;S;Color;Negro;CAS-S-N;;128000;79000;4
Casco integral;Cascos;unidad;Homologado, con visor antirrayas;Talle;M;Color;Negro;CAS-M-N;;128000;79000;6
Casco integral;Cascos;unidad;Homologado, con visor antirrayas;Talle;L;Color;Negro;CAS-L-N;;128000;79000;6
Casco integral;Cascos;unidad;Homologado, con visor antirrayas;Talle;M;Color;Rojo;CAS-M-R;;132000;81000;3
Casco rebatible;Cascos;unidad;;Talle;M;;;REB-M;;189000;121000;3
Casco rebatible;Cascos;unidad;;Talle;L;;;REB-L;;189000;121000;3
Guantes de cuero;Indumentaria;unidad;;Talle;M;;;GUA-M;;38500;21000;8
Guantes de cuero;Indumentaria;unidad;;Talle;L;;;GUA-L;;38500;21000;8
Campera cordura;Indumentaria;unidad;Con protecciones;Talle;L;;;CAM-L;;164000;102000;3
Campera cordura;Indumentaria;unidad;Con protecciones;Talle;XL;;;CAM-XL;;164000;102000;2
Aceite 4T 20W50;Lubricantes;unidad;Botella de 1 litro;;;;;ACE-4T;7790001000012;14500;8900;40
Aceite 2T sintético;Lubricantes;unidad;Botella de 1 litro;;;;;ACE-2T;7790001000029;12800;7700;24
Lubricante de cadena;Lubricantes;unidad;Aerosol de 400 ml;;;;;LUB-CAD;7790001000036;11900;6800;20
Kit de transmisión 110;Transmisión;unidad;Compatible con Honda Wave y Zanella ZB;;;;;KIT-110;;46500;27500;10
Kit de transmisión 150;Transmisión;unidad;Compatible con Honda CG y Yamaha YBR;;;;;KIT-150;;68900;42000;8
Pastillas de freno delanteras;Frenos;unidad;;Modelo;CG 150;;;PAS-CG;;13900;7600;16
Pastillas de freno delanteras;Frenos;unidad;;Modelo;CB 190;;;PAS-CB;;16400;9300;14
Batería 12V 7Ah;Electricidad;unidad;Gel, libre de mantenimiento;;;;;BAT-7;7790001000043;52000;33500;9
Lámpara H4;Electricidad;unidad;;;;;;LAM-H4;7790001000050;8900;4300;25
Bujía C7HSA;Motor;unidad;;;;;;BUJ-C7;7790001000067;6900;3600;50
Filtro de aceite;Motor;unidad;Compatible con Rouser NS200;;;;;FIL-ACE;7790001000074;7400;3900;22
Cubierta 2.75-18;Cubiertas;unidad;Delantera;;;;;CUB-275;;59800;39500;8
Cubierta 90/90-18;Cubiertas;unidad;Trasera;;;;;CUB-90;;74500;49800;8
Cámara 18;Cubiertas;unidad;;;;;;CAM-18;;12400;7100;20
Espejos universales;Accesorios;unidad;El par;;;;;ESP-U;;15900;8200;12
Candado de disco;Accesorios;unidad;Con alarma;;;;;CAN-D;;42800;25600;6
Manguera de nafta;Accesorios;metro;Transparente, de 5 mm;;;;;MAN-N;;2600;1250;50
`

// salida dice cuánto se vende cada cosa, comparada con las demás.
var salida = map[string]int{
	"ACE-4T": 22, "BUJ-C7": 14, "LUB-CAD": 9, "FIL-ACE": 9, "ACE-2T": 6, "LAM-H4": 8, "PAS-CG": 7, "PAS-CB": 5, "CAM-18": 6,
	"MAN-N": 5, "KIT-110": 5, "KIT-150": 4, "CUB-90": 4, "CUB-275": 3, "ESP-U": 4, "BAT-7": 4, "GUA-M": 3, "GUA-L": 3,
	"CAS-M-N": 3, "CAS-L-N": 3, "CAS-S-N": 1, "CAS-M-R": 1, "REB-M": 1, "REB-L": 1, "CAM-L": 1, "CAM-XL": 1, "CAN-D": 2,
}

// articulo es una variante con lo que hace falta para venderla y reponerla.
type articulo struct {
	contrato.VarianteVenta
	costo decimal.Decimal
	stock map[uuid.UUID]decimal.Decimal // por sucursal
}

type demo struct {
	api   string
	bd    *pgxpool.Pool
	ahora time.Time
	azar  *rand.Rand

	duena      persona
	centro     uuid.UUID
	norte      uuid.UUID
	empleada   persona // en el Centro
	encargado  persona // en Norte
	articulos  []*articulo
	proveedor  uuid.UUID
	efectivo   uuid.UUID // la promoción por pagar en efectivo
	bujias     uuid.UUID // la promoción 4x3
	documentos map[string][]fechado
}

func (d *demo) cargar(ctx context.Context) error {
	zona, err := time.LoadLocation(zonaDelNegocio)
	if err != nil {
		return fmt.Errorf("zona horaria: %w", err)
	}
	d.ahora = d.ahora.In(zona)
	d.azar = rand.New(rand.NewPCG(7, 7)) //nolint:gosec // siempre los mismos datos, a propósito
	d.documentos = map[string][]fechado{}
	inicio := primerDia(d.ahora).AddDate(0, -mesesDeHistoria, 0).Add(9 * time.Hour)

	if d.duena, err = entrar(ctx, d.api, "marta@lacurva.test", "Marta Sosa"); err != nil {
		return err
	}
	var yo contrato.Yo
	if err := d.duena.pedir(ctx, "GET", "/v1/me", nil, &yo); err != nil {
		return err
	}
	if len(yo.Membresias) > 0 {
		fmt.Println("El comercio de ejemplo ya estaba cargado.")
		contarComoEntrar()
		return nil
	}

	fmt.Println("Cargando", nombreDelNegocio, "por la API. Tarda menos de un minuto.")
	for _, paso := range []func(context.Context, time.Time) error{d.abrir, d.armarEquipo, d.promocionar, d.trabajar, d.anotarGastos} {
		if err := paso(ctx, inicio); err != nil {
			return err
		}
	}
	if err := d.correrFechas(ctx, d.duena.negocio, inicio); err != nil {
		return err
	}
	if err := d.cargarExternos(ctx, inicio); err != nil {
		return err
	}
	fmt.Printf("Listo: %d ventas, %d compras.\n", len(d.documentos["ventas"]), len(d.documentos["compras"]))
	contarComoEntrar()
	return nil
}

func contarComoEntrar() {
	fmt.Println(`
Entrá con cualquiera de estos emails, sin contraseña:
  marta@lacurva.test    dueña
  nahuel@lacurva.test   encargado de Norte
  luz@lacurva.test      empleada del Centro`)
}

func (d *demo) anotar(tabla string, id uuid.UUID, cuando time.Time) {
	d.documentos[tabla] = append(d.documentos[tabla], fechado{id, cuando})
}

// abrir crea el negocio, importa la planilla y abre la segunda sucursal.
func (d *demo) abrir(ctx context.Context, inicio time.Time) error {
	centro := "Centro"
	zona := zonaDelNegocio
	var n contrato.Negocio
	err := d.duena.pedir(ctx, "POST", "/v1/negocios", contrato.NegocioNuevo{
		Nombre: nombreDelNegocio, Sucursal: &centro, ZonaHoraria: &zona, CondicionIva: contrato.Monotributo,
	}, &n)
	if err != nil {
		return err
	}
	d.duena = d.duena.en(n.Id)
	if err := d.activarPlan(ctx, n.Id); err != nil {
		return fmt.Errorf("activar el plan: %w", err)
	}
	var sucursales []contrato.Sucursal
	if err := d.duena.pedir(ctx, "GET", "/v1/sucursales", nil, &sucursales); err != nil {
		return err
	}
	d.centro = sucursales[0].Id

	importacion := contrato.ImportacionPedida{Id: nuevoID(), SucursalId: d.centro, Csv: planilla, Confirmar: true}
	var informe contrato.ImportacionInforme
	if err := d.duena.pedir(ctx, "POST", "/v1/importaciones", importacion, &informe); err != nil {
		return err
	}
	if !informe.Confirmada {
		return fmt.Errorf("la planilla de ejemplo tiene errores: %+v", informe.Errores)
	}
	d.anotar("importaciones", importacion.Id, inicio)

	var norte contrato.Sucursal
	err = d.duena.pedir(ctx, "POST", "/v1/sucursales", contrato.SucursalNueva{Nombre: "Norte", CopiarPreciosDe: &d.centro}, &norte)
	if err != nil {
		return err
	}
	d.norte = norte.Id

	var proveedor contrato.Etiqueta
	if err := d.duena.pedir(ctx, "POST", "/v1/proveedores", contrato.EtiquetaNueva{Nombre: "Distribuidora Ruta 8"}, &proveedor); err != nil {
		return err
	}
	d.proveedor = proveedor.Id
	return d.leerArticulos(ctx)
}

// leerArticulos trae las variantes con sus ID. El costo sale de la planilla.
func (d *demo) leerArticulos(ctx context.Context) error {
	for _, fila := range strings.Split(strings.TrimSpace(planilla), "\n")[1:] {
		c := strings.Split(fila, ";")
		sku := c[8]
		var vs []contrato.VarianteVenta
		ruta := "/v1/variantes?limite=1&sucursal_id=" + d.centro.String() + "&buscar=" + url.QueryEscape(sku)
		if err := d.duena.pedir(ctx, "GET", ruta, nil, &vs); err != nil {
			return err
		}
		if len(vs) != 1 {
			return fmt.Errorf("no se encontró %s", sku)
		}
		d.articulos = append(d.articulos, &articulo{
			VarianteVenta: vs[0],
			costo:         decimal.RequireFromString(c[11]),
			stock:         map[uuid.UUID]decimal.Decimal{d.centro: vs[0].Stock, d.norte: decimal.Zero},
		})
	}
	return nil
}

// armarEquipo invita a dos personas, que aceptan.
func (d *demo) armarEquipo(ctx context.Context, _ time.Time) (err error) {
	d.empleada, err = d.sumar(ctx, "luz@lacurva.test", "Luz Ferreyra", contrato.RolInvitadoEmpleado, d.centro)
	if err != nil {
		return err
	}
	d.encargado, err = d.sumar(ctx, "nahuel@lacurva.test", "Nahuel Ríos", contrato.RolInvitadoEncargado, d.norte)
	return err
}

func (d *demo) sumar(ctx context.Context, email, nombre string, rol contrato.RolInvitado, sucursal uuid.UUID) (persona, error) {
	var i contrato.InvitacionCreada
	if err := d.duena.pedir(ctx, "POST", "/v1/invitaciones", contrato.InvitacionNueva{Rol: rol, SucursalId: sucursal}, &i); err != nil {
		return persona{}, err
	}
	p, err := entrar(ctx, d.api, email, nombre)
	if err != nil {
		return p, err
	}
	// La primera vez que alguien entra, la app pide sus datos: así queda su nombre.
	if err := p.pedir(ctx, "GET", "/v1/me", nil, nil); err != nil {
		return p, err
	}
	if err := p.pedir(ctx, "POST", "/v1/invitaciones/aceptar", contrato.InvitacionCodigo{Codigo: i.Codigo}, nil); err != nil {
		return p, err
	}
	return p.en(d.duena.negocio), nil
}

func (d *demo) promocionar(ctx context.Context, inicio time.Time) error {
	desde, hasta := openapi_types.Date{Time: inicio}, openapi_types.Date{Time: d.ahora.AddDate(0, 2, 0)}
	medio, diez := contrato.MedioPagoEfectivo, decimal.NewFromInt(10)
	var p contrato.Promocion
	err := d.duena.pedir(ctx, "POST", "/v1/promociones", contrato.PromocionNueva{
		Nombre: "10 % en efectivo", Tipo: contrato.TipoPromocionMedioPago, MedioPago: &medio, Porcentaje: &diez, Desde: desde, Hasta: hasta,
	}, &p)
	if err != nil {
		return err
	}
	d.efectivo = p.Id

	lleva, paga, gratis, combina := 4, 3, contrato.MenorPrecio, false
	bujia := d.articulo("BUJ-C7").ProductoId
	err = d.duena.pedir(ctx, "POST", "/v1/promociones", contrato.PromocionNueva{
		Nombre: "Bujías 4x3", Tipo: contrato.TipoPromocionCantidad, Lleva: &lleva, Paga: &paga, Gratis: &gratis, CombinaVariantes: &combina, ProductoIds: &[]uuid.UUID{bujia}, Desde: desde, Hasta: hasta,
	}, &p)
	d.bujias = p.Id
	return err
}

func (d *demo) articulo(sku string) *articulo {
	for _, a := range d.articulos {
		if a.Sku != nil && *a.Sku == sku {
			return a
		}
	}
	panic("no hay ningún " + sku)
}

// trabajar pasa los días de a uno: reponer, vender, y cada tanto anular o devolver.
func (d *demo) trabajar(ctx context.Context, inicio time.Time) error {
	for dia := inicio; dia.Before(d.ahora); dia = dia.AddDate(0, 0, 1) {
		if dia.Day() == 1 && dia.After(inicio) {
			if err := d.aumentar(ctx); err != nil {
				return err
			}
		}
		if dia.Weekday() == time.Sunday {
			continue
		}
		for _, l := range []struct {
			sucursal uuid.UUID
			atiende  persona
			ventas   int
		}{
			{d.centro, d.empleada, 5 + d.azar.IntN(6)},
			{d.norte, d.encargado, 2 + d.azar.IntN(4)},
		} {
			if dia.Weekday() == time.Monday || dia.Equal(inicio) {
				if err := d.reponer(ctx, l.sucursal, dia); err != nil {
					return err
				}
			}
			for i := range l.ventas {
				hora := dia.Add(time.Duration(i*50+d.azar.IntN(45)) * time.Minute)
				if hora.After(d.ahora) {
					break
				}
				if err := d.vender(ctx, l.atiende, l.sucursal, hora); err != nil {
					return err
				}
			}
		}
	}
	return d.dejarAlgoBajo(ctx)
}

// reponer compra lo que está por terminarse.
func (d *demo) reponer(ctx context.Context, sucursal uuid.UUID, dia time.Time) error {
	compra := contrato.CompraNueva{Id: nuevoID(), SucursalId: sucursal, ProveedorId: &d.proveedor}
	for _, a := range d.articulos {
		semana := decimal.NewFromInt(int64(salida[*a.Sku]/2 + 2))
		if a.stock[sucursal].GreaterThan(semana) {
			continue
		}
		cuantos := semana.Mul(decimal.NewFromInt(3))
		compra.Lineas = append(compra.Lineas, contrato.CompraLineaNueva{VarianteId: a.Id, Cantidad: cuantos, CostoUnitario: a.costo})
		a.stock[sucursal] = a.stock[sucursal].Add(cuantos)
	}
	if len(compra.Lineas) == 0 {
		return nil
	}
	if err := d.duena.pedir(ctx, "POST", "/v1/compras", compra, nil); err != nil {
		return err
	}
	d.anotar("compras", compra.Id, dia.Add(-30*time.Minute))
	return nil
}

func (d *demo) vender(ctx context.Context, quien persona, sucursal uuid.UUID, cuando time.Time) error {
	b := contrato.BorradorVenta{SucursalId: sucursal, Pagos: []contrato.Pago{}}
	for range 1 + d.azar.IntN(3) {
		a := d.elegir()
		cantidad := decimal.NewFromInt(1)
		linea := contrato.LineaPedida{VarianteId: a.Id}
		switch {
		case a.Unidad == contrato.UnidadMetro:
			cantidad = decimal.NewFromInt(int64(1 + d.azar.IntN(6))).Div(decimal.NewFromInt(2))
		case a.ProductoId == d.articulo("BUJ-C7").ProductoId && d.azar.IntN(3) == 0:
			cantidad, linea.PromocionId = decimal.NewFromInt(4), &d.bujias
		case salida[*a.Sku] > 5:
			cantidad = decimal.NewFromInt(int64(1 + d.azar.IntN(2)))
		}
		repetida := false
		for _, l := range b.Lineas {
			repetida = repetida || l.VarianteId == a.Id
		}
		if repetida || a.stock[sucursal].LessThan(cantidad) {
			continue
		}
		linea.Cantidad = cantidad
		a.stock[sucursal] = a.stock[sucursal].Sub(cantidad)
		b.Lineas = append(b.Lineas, linea)
	}
	if len(b.Lineas) == 0 {
		return nil
	}

	medio := []contrato.MedioPago{
		contrato.MedioPagoEfectivo, contrato.MedioPagoEfectivo, contrato.MedioPagoEfectivo, contrato.MedioPagoDebito, contrato.MedioPagoDebito,
		contrato.MedioPagoCredito, contrato.MedioPagoTransferencia, contrato.MedioPagoMercadoPago, contrato.MedioPagoMercadoPago,
	}[d.azar.IntN(9)]
	b.Pagos = []contrato.Pago{{Medio: medio, Monto: decimal.Zero}}
	if medio == contrato.MedioPagoEfectivo && d.azar.IntN(2) == 0 {
		b.PromocionMedioId = &d.efectivo
	}
	var previa contrato.VistaPrevia
	if err := quien.pedir(ctx, "POST", "/v1/ventas/vista-previa", b, &previa); err != nil {
		return err
	}
	venta := contrato.VentaNueva{
		Id: nuevoID(), SucursalId: sucursal, Lineas: b.Lineas, PromocionMedioId: b.PromocionMedioId,
		Pagos: []contrato.Pago{{Medio: medio, Monto: previa.Total}}, Total: previa.Total,
	}
	var v contrato.Venta
	if err := quien.pedir(ctx, "POST", "/v1/ventas", venta, &v); err != nil {
		return err
	}
	d.anotar("ventas", v.Id, cuando)
	return d.deshacer(ctx, v, cuando)
}

// deshacer anula una venta de cada 90 y registra una devolución cada 45.
func (d *demo) deshacer(ctx context.Context, v contrato.Venta, cuando time.Time) error {
	linea := v.Lineas[0]
	switch d.azar.IntN(90) {
	case 0:
		err := d.duena.pedir(ctx, "POST", "/v1/ventas/"+v.Id.String()+"/anular", contrato.Motivo{Motivo: "Se cargó dos veces"}, nil)
		if err != nil {
			return err
		}
		for _, l := range v.Lineas {
			d.volvio(v.Sucursal.Id, l.VarianteId, l.Cantidad)
		}
	case 1, 2:
		dev := contrato.DevolucionNueva{
			Id: nuevoID(), MedioReintegro: v.Pagos[0].Medio,
			Lineas: []contrato.DevolucionLineaNueva{{VentaLineaId: linea.Id, Cantidad: linea.Cantidad}},
		}
		if err := d.duena.pedir(ctx, "POST", "/v1/ventas/"+v.Id.String()+"/devoluciones", dev, nil); err != nil {
			return err
		}
		// Vuelve al otro día, salvo que todavía no haya llegado.
		if otroDia := cuando.AddDate(0, 0, 1); otroDia.Before(d.ahora) {
			cuando = otroDia
		}
		d.anotar("devoluciones", dev.Id, cuando.Add(time.Minute))
		d.volvio(v.Sucursal.Id, linea.VarianteId, linea.Cantidad)
	}
	return nil
}

func (d *demo) volvio(sucursal, variante uuid.UUID, cantidad decimal.Decimal) {
	for _, a := range d.articulos {
		if a.Id == variante {
			a.stock[sucursal] = a.stock[sucursal].Add(cantidad)
		}
	}
}

// elegir saca un artículo al azar: lo que más sale, más seguido.
func (d *demo) elegir() *articulo {
	total := 0
	for _, a := range d.articulos {
		total += salida[*a.Sku]
	}
	n := d.azar.IntN(total)
	for _, a := range d.articulos {
		if n -= salida[*a.Sku]; n < 0 {
			return a
		}
	}
	return d.articulos[0]
}

// aumentar sube los precios una vez por mes, y los costos parecido.
func (d *demo) aumentar(ctx context.Context) error {
	cien := contrato.RedondeoN100
	var s contrato.PreciosSimulados
	err := d.duena.pedir(ctx, "POST", "/v1/precios/aumento", contrato.AumentoPedido{
		Porcentaje: decimal.NewFromFloat(2.2 + d.azar.Float64()*1.4).Round(1), RedondearA: &cien,
	}, &s)
	if err != nil {
		return err
	}
	precios := contrato.PreciosNuevos{}
	for _, p := range s.Precios {
		precios.Precios = append(precios.Precios, contrato.PrecioNuevo{SucursalId: p.SucursalId, VarianteId: p.VarianteId, Precio: p.Nuevo, Anterior: p.Anterior})
	}
	if err := d.duena.pedir(ctx, "PUT", "/v1/precios", precios, nil); err != nil {
		return err
	}
	suba := decimal.NewFromFloat(1.02 + d.azar.Float64()*0.012)
	for _, a := range d.articulos {
		a.costo = a.costo.Mul(suba).Round(0)
	}
	return nil
}

// dejarAlgoBajo pone mínimos, para que se vea la alerta de stock.
func (d *demo) dejarAlgoBajo(ctx context.Context) error {
	for _, sku := range []string{"ACE-4T", "BUJ-C7", "FIL-ACE", "PAS-CG", "BAT-7", "CAS-M-N"} {
		a := d.articulo(sku)
		minimo := a.stock[d.centro].Add(decimal.NewFromInt(2))
		if sku == "ACE-4T" || sku == "BUJ-C7" {
			minimo = decimal.NewFromInt(3)
		}
		err := d.duena.pedir(ctx, "PUT", "/v1/variantes/"+a.Id.String()+"/minimo", contrato.MinimoNuevo{SucursalId: d.centro, Minimo: &minimo}, nil)
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *demo) anotarGastos(ctx context.Context, inicio time.Time) error {
	var categorias []contrato.Etiqueta
	if err := d.duena.pedir(ctx, "GET", "/v1/gasto-categorias", nil, &categorias); err != nil {
		return err
	}
	fijos := []struct {
		categoria string
		dia       int
		monto     float64
		detalle   string
		sucursal  *uuid.UUID
	}{
		{"Alquiler", 5, 620000, "Local del Centro", &d.centro},
		{"Alquiler", 5, 410000, "Local de Norte", &d.norte},
		{"Sueldos", 4, 1650000, "", nil},
		{"Servicios", 12, 98000, "Luz e internet", nil},
		{"Impuestos", 20, 145000, "Monotributo e ingresos brutos", nil},
		{"Publicidad", 15, 60000, "Instagram", nil},
	}
	for mes := primerDia(inicio); mes.Before(d.ahora); mes = mes.AddDate(0, 1, 0) {
		for i, g := range fijos {
			fecha := mes.AddDate(0, 0, g.dia-1)
			if fecha.After(d.ahora) {
				continue
			}
			for _, c := range categorias {
				if c.Nombre != g.categoria {
					continue
				}
				err := d.duena.pedir(ctx, "POST", "/v1/gastos", contrato.GastoNuevo{
					Id: nuevoID(), CategoriaId: c.Id, Fecha: openapi_types.Date{Time: fecha}, SucursalId: g.sucursal,
					Descripcion: &g.detalle, Monto: decimal.NewFromFloat(g.monto).Round(0),
				}, nil)
				if err != nil {
					return err
				}
			}
			fijos[i].monto *= 1.02
		}
	}
	return nil
}

func nuevoID() uuid.UUID { return uuid.Must(uuid.NewV7()) }
