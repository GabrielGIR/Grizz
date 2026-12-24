package analisis_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func ver(ctx context.Context, m *analisis.Manejador, negocioID uuid.UUID, mes *contrato.Mes, expresado contrato.VerDashboardParamsExpresado) (contrato.Dashboard, error) {
	r, err := m.VerDashboard(ctx, contrato.VerDashboardRequestObject{
		Params: contrato.VerDashboardParams{XNegocioId: negocioID, Mes: mes, Expresado: &expresado},
	})
	if err != nil {
		return contrato.Dashboard{}, err
	}
	return contrato.Dashboard(r.(contrato.VerDashboard200JSONResponse)), nil
}

func (n negocio) dashboard(t *testing.T, m *analisis.Manejador, mes string, expresado contrato.VerDashboardParamsExpresado) contrato.Dashboard {
	t.Helper()
	d, err := ver(n.ctx, m, n.ID, &mes, expresado)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Las tres que siguen pasan una respuesta a texto, para leer la cuenta completa
// en el test: "ventas - devoluciones - costo - gastos = ganancia (margen)".

func cuenta(r contrato.Resumen) string {
	return fmt.Sprintf("%s - %s - %s - %s = %s (%s)", r.Ventas, r.Devoluciones, r.Costo, r.Gastos, r.Ganancia, porciento(r.Margen))
}

func tabla(filas []contrato.FilaMargen) string {
	var partes []string
	for _, f := range filas {
		partes = append(partes, fmt.Sprintf("%s: %s - %s = %s (%s)", f.Nombre, f.Ventas, f.Costo, f.Ganancia, porciento(f.Margen)))
	}
	return strings.Join(partes, ", ")
}

func serie(meses []contrato.MesDeSerie) string {
	var partes []string
	for _, m := range meses {
		parte := fmt.Sprintf("%s: %s y %s", m.Mes, m.Ventas, m.Ganancia)
		if m.Pendiente {
			parte += " pendiente"
		}
		partes = append(partes, parte)
	}
	return strings.Join(partes, ", ")
}

func medios(lista []contrato.MontoPorMedio) string {
	var partes []string
	for _, m := range lista {
		partes = append(partes, fmt.Sprintf("%s %s", m.Medio, m.Monto))
	}
	return strings.Join(partes, ", ")
}

func porciento(d *decimal.Decimal) string {
	if d == nil {
		return "sin margen"
	}
	return d.String() + "%"
}

func comparar(t *testing.T, que, obtenido, esperado string) {
	t.Helper()
	if obtenido != esperado {
		t.Errorf("%s:\n  dio      %s\n  esperaba %s", que, obtenido, esperado)
	}
}

func TestDashboard(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	casco, guantes := n.CrearProducto(t, "Casco"), n.CrearProducto(t, "Guantes")
	base.Ejecutar(t, `UPDATE categorias SET nombre = 'Cascos' WHERE id = $1`, casco.CategoriaID)
	base.Ejecutar(t, `UPDATE categorias SET nombre = 'Ropa' WHERE id = $1`, guantes.CategoriaID)
	norte := n.CrearSucursal(t, "Norte")

	// A las 23:30 del 28 de febrero en Argentina, en UTC ya es marzo.
	febrero := n.vender(t, "2025-02-28 23:30", pagos{"efectivo": "1000"}, linea{casco, "1", "1000", "0", "600"})

	// Con IVA: 2420 / 1,21 = 2000 y 331,50 / 1,105 = 300.
	n.vender(t, "2025-03-01 00:00", pagos{"efectivo": "2000", "credito": "751.50"},
		linea{casco, "2", "2420", "21", "700.1234"}, linea{guantes, "3", "331.50", "10.5", "50"})
	n.venderEn(t, norte, "2025-03-31 23:59", pagos{"mercado_pago": "100"}, linea{guantes, "1", "100", "0", "40"})
	n.anular(t, n.vender(t, "2025-03-10 12:00", pagos{"efectivo": "9999"}, linea{casco, "1", "9999", "21", "1"}))
	// Lo devuelto cuenta en el mes en que se devuelve (RN-16).
	n.devolver(t, "2025-03-20 10:00", "transferencia", febrero, 0, "1", "1000")

	n.vender(t, "2025-04-01 00:00", pagos{"efectivo": "5000"}, linea{casco, "1", "5000", "0", "1"})

	n.gastar(t, m, "2025-03-31", "500")
	malo := n.gastar(t, m, "2025-03-15", "7777")
	if _, err := anular(n.ctx, m, n.ID, malo.Id, "error"); err != nil {
		t.Fatal(err)
	}
	n.gastar(t, m, "2025-04-01", "9")

	// Los datos de otro negocio no se mezclan.
	otro := abrir(t, base, "2025-01-10")
	otro.vender(t, "2025-03-10 12:00", pagos{"efectivo": "333"}, linea{otro.CrearProducto(t, "Ajeno"), "1", "333", "0", "1"})
	otro.gastar(t, m, "2025-03-10", "333")

	d := n.dashboard(t, m, "2025-03", "pesos")
	comparar(t, "resumen", cuenta(d.Resumen), "2400 - 1000 - 990.25 - 500 = -90.25 (-6.4%)")
	comparar(t, "anterior", cuenta(*d.Anterior), "1000 - 0 - 600 - 0 = 400 (40%)")
	comparar(t, "por producto", tabla(d.PorProducto), "Casco: 1000 - 800.25 = 199.75 (20%), Guantes: 400 - 190 = 210 (52.5%)")
	comparar(t, "por categoría", tabla(d.PorCategoria), "Cascos: 1000 - 800.25 = 199.75 (20%), Ropa: 400 - 190 = 210 (52.5%)")
	comparar(t, "por medio", medios(d.PorMedio), "efectivo 2000, credito 751.5, transferencia -1000, mercado_pago 100")
	comparar(t, "serie", serie(d.Serie), "2025-01: 0 y 0, 2025-02: 1000 y 400, 2025-03: 2400 y -90.25")
	if d.Mes != "2025-03" || d.PrimerMes != "2025-01" || d.Expresado != "pesos" || d.EnCurso || d.SinCotizacion ||
		d.Hasta.Format(time.DateOnly) != "2025-03-31" || d.Ipc.Base != nil || d.Ipc.Pendiente {
		t.Errorf("el resto: %+v", d)
	}

	// Un mes con devoluciones y sin ventas no tiene margen.
	n.devolver(t, "2025-05-02 10:00", "efectivo", febrero, 0, "0.5", "1")
	d = n.dashboard(t, m, "2025-05", "pesos")
	comparar(t, "solo devoluciones", cuenta(d.Resumen), "0 - 1 - -300 - 0 = 299 (sin margen)")
	comparar(t, "su producto", tabla(d.PorProducto), "Casco: -1 - -300 = 299 (sin margen)")

	// Y uno vacío tiene listas vacías, no null.
	d = n.dashboard(t, m, "2025-01", "pesos")
	if d.PorProducto == nil || d.PorCategoria == nil || d.PorMedio == nil || d.Anterior != nil {
		t.Errorf("un mes vacío: %+v", d)
	}
	comparar(t, "vacío", cuenta(d.Resumen), "0 - 0 - 0 - 0 = 0 (sin margen)")
}

// Con muchos productos y centavos, la tabla tiene que sumar las ventas netas del
// resumen (CU-18). Cada línea se redondea al sacarle el IVA, y si no se hiciera
// siempre igual, las dos sumas no darían lo mismo.
func TestLosProductosSumanElResumen(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	alicuotas := []string{"0", "10.5", "21", "27"}
	esperado := decimal.Zero
	for i := range 12 {
		p := n.CrearProducto(t, fmt.Sprintf("Producto %02d", i))
		total := decimal.New(int64(1003+i*7), -2)
		alicuota := alicuotas[i%len(alicuotas)]
		l := linea{p, "3", total.String(), alicuota, "1.3333"}
		v := n.vender(t, "2025-02-10 10:00", pagos{"efectivo": total.Mul(numero("2")).String()}, l, l)
		n.devolver(t, "2025-02-11 10:00", "efectivo", v, 0, "1", "3.35")

		sinIVA := func(monto decimal.Decimal) decimal.Decimal {
			return monto.Div(numero("1").Add(numero(alicuota).Div(numero("100")))).Round(2)
		}
		esperado = esperado.Add(sinIVA(total)).Add(sinIVA(total)).Sub(sinIVA(numero("3.35")))
	}
	d := n.dashboard(t, m, "2025-02", "pesos")
	suma := decimal.Zero
	for i, f := range d.PorProducto {
		suma = suma.Add(f.Ventas)
		if i > 0 && f.Ventas.GreaterThan(d.PorProducto[i-1].Ventas) {
			t.Errorf("%s está después de uno que vendió menos", f.Nombre)
		}
	}
	netas := d.Resumen.Ventas.Sub(d.Resumen.Devoluciones)
	if !suma.Equal(netas) || !suma.Equal(esperado) {
		t.Errorf("los productos suman %s, el resumen dice %s y tenía que dar %s", suma, netas, esperado)
	}
}

// Tres unidades por $99,99 con IVA son $82,64 sin IVA. Devueltas de a una, $33,33
// cada vez, el neto de cada devolución da $27,55: sumarían $82,65 y quedaría un
// centavo perdido en una venta que ya no existe.
func TestDevolverEnPartesNoDejaCentavos(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	v := n.vender(t, "2025-02-10 10:00", pagos{"efectivo": "99.99"}, linea{n.CrearProducto(t, "Casco"), "3", "99.99", "21", "10"})
	n.devolver(t, "2025-02-11 10:00", "efectivo", v, 0, "1", "33.33")
	n.devolver(t, "2025-02-12 10:00", "efectivo", v, 0, "1", "33.33")
	// La última, en otro mes: cada mes tiene lo suyo y entre los dos cierran.
	n.devolver(t, "2025-03-01 10:00", "efectivo", v, 0, "1", "33.33")

	comparar(t, "febrero", cuenta(n.dashboard(t, m, "2025-02", "pesos").Resumen), "82.64 - 55.09 - 10 - 0 = 17.55 (63.7%)")
	comparar(t, "marzo", cuenta(n.dashboard(t, m, "2025-03", "pesos").Resumen), "0 - 27.55 - -10 - 0 = -17.55 (sin margen)")
}

func TestMesesDelDashboard(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-03-10")

	d := n.dashboard(t, m, "2025-03", "pesos")
	if d.PrimerMes != "2025-03" || d.Anterior != nil || len(d.Serie) != 1 {
		t.Errorf("el primer mes: %+v", d)
	}
	if _, err := ver(n.ctx, m, n.ID, puntero("2025-02"), "pesos"); codigo(err) != "mes_sin_datos" || !strings.Contains(err.Error(), "2025-03") {
		t.Errorf("antes de abrir: %v", err)
	}

	// Un gasto cargado con fecha anterior abre esos meses; uno anulado, no.
	n.gastar(t, m, "2024-12-05", "10")
	malo := n.gastar(t, m, "2024-01-05", "10")
	if _, err := anular(n.ctx, m, n.ID, malo.Id, "error"); err != nil {
		t.Fatal(err)
	}
	if _, err := ver(n.ctx, m, n.ID, puntero("2024-11"), "pesos"); codigo(err) != "mes_sin_datos" {
		t.Errorf("antes del primer gasto: %v", err)
	}
	d = n.dashboard(t, m, "2025-02", "pesos")
	comparar(t, "serie corta", serie(d.Serie), "2024-12: 0 y -10, 2025-01: 0 y 0, 2025-02: 0 y 0")
	d = n.dashboard(t, m, "2025-08", "pesos")
	if d.PrimerMes != "2024-12" || len(d.Serie) != 6 || d.Serie[0].Mes != "2025-03" || d.Serie[5].Mes != "2025-08" {
		t.Errorf("serie larga: %+v", d.Serie)
	}

	// Sin mes, es el que está en curso, hasta hoy.
	hoy := time.Now().In(hora(t, "2025-01-01 00:00").Location())
	d, err := ver(n.ctx, m, n.ID, nil, "pesos")
	if err != nil || !d.EnCurso || d.Mes != hoy.Format("2006-01") || d.Hasta.Format(time.DateOnly) != hoy.Format(time.DateOnly) {
		t.Errorf("sin mes: %+v, %v", d, err)
	}
	siguiente := time.Date(hoy.Year(), hoy.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	if _, err := ver(n.ctx, m, n.ID, &siguiente, "pesos"); codigo(err) != "mes_futuro" {
		t.Errorf("el mes que viene: %v", err)
	}
}

// vaciarExternos deja sin IPC ni cotizaciones, que son comunes a todos los tests.
func vaciarExternos(t *testing.T, base *dbtest.Base) {
	t.Helper()
	base.Ejecutar(t, `DELETE FROM ipc_mensual`)
	base.Ejecutar(t, `DELETE FROM cotizaciones_dolar`)
}

func TestDashboardEnPesosReales(t *testing.T) {
	base, m := montar(t)
	vaciarExternos(t, base)
	n := abrir(t, base, "2025-01-10")
	p := n.CrearProducto(t, "Casco")
	n.vender(t, "2025-01-15 10:00", pagos{"efectivo": "1000"}, linea{p, "1", "1000", "0", "500"})
	n.gastar(t, m, "2025-02-10", "110")
	n.vender(t, "2025-03-15 10:00", pagos{"efectivo": "121"}, linea{p, "1", "121", "0", "0"})
	n.vender(t, "2025-04-15 10:00", pagos{"efectivo": "50"}, linea{p, "1", "50", "0", "0"})

	d := n.dashboard(t, m, "2025-02", "reales")
	comparar(t, "sin ningún IPC", serie(d.Serie), "2025-01: 1000 y 500 pendiente, 2025-02: 0 y -110 pendiente")
	if d.Ipc.Base != nil || !d.Ipc.Pendiente {
		t.Errorf("sin ningún IPC: %+v", d.Ipc)
	}

	base.Ejecutar(t, `INSERT INTO ipc_mensual (mes, indice) VALUES ('2024-12-01', 90), ('2025-01-01', 100), ('2025-02-01', 110), ('2025-03-01', 121)`)
	d = n.dashboard(t, m, "2025-04", "reales")
	comparar(t, "un mes sin publicar", serie(d.Serie),
		"2025-01: 1210 y 605, 2025-02: 0 y -121, 2025-03: 121 y 121, 2025-04: 50 y 50 pendiente")
	if d.Ipc.Base == nil || *d.Ipc.Base != "2025-03" || !d.Ipc.Pendiente {
		t.Errorf("un mes sin publicar: %+v", d.Ipc)
	}

	// La base es el último publicado, aunque se mire un mes más viejo.
	d = n.dashboard(t, m, "2025-01", "reales")
	comparar(t, "enero", cuenta(d.Resumen), "1210 - 0 - 605 - 0 = 605 (50%)")
	comparar(t, "enero por producto", tabla(d.PorProducto), "Casco: 1210 - 605 = 605 (50%)")
	comparar(t, "enero por medio", medios(d.PorMedio), "efectivo 1210")
	if *d.Ipc.Base != "2025-03" || d.Ipc.Pendiente || d.Expresado != "reales" {
		t.Errorf("enero: %+v", d.Ipc)
	}
}

func TestDashboardEnDolares(t *testing.T) {
	base, m := montar(t)
	vaciarExternos(t, base)
	base.Ejecutar(t, `INSERT INTO cotizaciones_dolar (tipo, fecha, compra, venta) VALUES
		('blue', '2025-03-03', 1, 1000), ('blue', '2025-03-10', 1, 1250), ('blue', '2025-04-02', 1, 900),
		('oficial', '2025-02-28', 1, 500)`)
	n := abrir(t, base, "2025-02-10")
	p := n.CrearProducto(t, "Casco")

	n.vender(t, "2025-03-02 23:59", pagos{"efectivo": "800"}, linea{p, "1", "800", "0", "100"}) // antes de la primera
	v := n.vender(t, "2025-03-09 23:59", pagos{"efectivo": "1000"}, linea{p, "1", "1000", "0", "500"})
	n.vender(t, "2025-03-10 00:00", pagos{"debito": "2500"}, linea{p, "1", "2500", "0", "1250"})
	n.gastar(t, m, "2025-03-12", "625")
	// La devolución va a la cotización del día en que se devuelve, también su costo.
	n.devolver(t, "2025-04-03 10:00", "efectivo", v, 0, "1", "900")
	n.vender(t, "2025-04-05 10:00", pagos{"efectivo": "904.50"}, linea{p, "1", "904.50", "0", "0"})

	d := n.dashboard(t, m, "2025-03", "blue")
	comparar(t, "marzo", cuenta(d.Resumen), "3 - 0 - 1.5 - 0.5 = 1 (33.3%)")
	comparar(t, "marzo por medio", medios(d.PorMedio), "efectivo 1, debito 2")
	if !d.SinCotizacion {
		t.Error("marzo: falta avisar que hay una venta sin cotización")
	}
	d = n.dashboard(t, m, "2025-04", "blue")
	// 904,50 / 900 = 1,005 justo, que se redondea para arriba. 500 / 900 = 0,56.
	comparar(t, "abril", cuenta(d.Resumen), "1.01 - 1 - -0.56 - 0 = 0.57 (11211.1%)")
	if !d.SinCotizacion {
		t.Error("abril: falta avisar que hay un mes de la serie con una venta sin cotización")
	}

	d = n.dashboard(t, m, "2025-03", "oficial")
	comparar(t, "marzo al oficial", cuenta(d.Resumen), "8.6 - 0 - 3.7 - 1.25 = 3.65 (42.4%)")
	if d.SinCotizacion {
		t.Error("al oficial están todas")
	}

	// 0,07 - 0,04 dólares: el margen es el mismo 40% que en pesos.
	n.vender(t, "2025-05-10 10:00", pagos{"efectivo": "35"}, linea{p, "1", "35", "0", "21"})
	d = n.dashboard(t, m, "2025-05", "oficial")
	comparar(t, "un producto barato", tabla(d.PorProducto), "Casco: 0.07 - 0.04 = 0.03 (40%)")

	// Sin convertir no hay nada que avisar.
	if d = n.dashboard(t, m, "2025-03", "pesos"); d.SinCotizacion {
		t.Error("en pesos avisa que faltan cotizaciones")
	}
}
