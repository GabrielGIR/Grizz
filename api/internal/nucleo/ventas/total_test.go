package ventas

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	remeraS = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	remeraM = uuid.MustParse("00000000-0000-7000-8000-000000000002")
	gorra   = uuid.MustParse("00000000-0000-7000-8000-000000000003")
	promo1  = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	promo2  = uuid.MustParse("00000000-0000-7000-8000-0000000000a2")
)

func n(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func linea(variante uuid.UUID, cantidad, precio string, d Descuento) Linea {
	return Linea{VarianteID: variante, Cantidad: n(cantidad), PrecioLista: n(precio), Descuento: d}
}

func TestTotales(t *testing.T) {
	dosPorUno := Cantidad{PromocionID: promo1, Lleva: 2, Paga: 1}
	combinado := Cantidad{PromocionID: promo1, Lleva: 2, Paga: 1, Combina: true}
	caras := Cantidad{PromocionID: promo1, Lleva: 2, Paga: 1, Combina: true, GratisMayorPrecio: true}
	otra := Cantidad{PromocionID: promo2, Lleva: 2, Paga: 1, Combina: true}

	casos := []struct {
		nombre    string
		lineas    []Linea
		medio     string
		esperados []string
	}{
		{"precio de lista", []Linea{linea(gorra, "3", "1500", nil)}, "0", []string{"4500"}},
		{"por peso, redondea la línea", []Linea{linea(gorra, "0.333", "999.99", nil)}, "0", []string{"333"}},
		{"precio manual", []Linea{linea(gorra, "2", "1500", PrecioManual{n("1200")})}, "0", []string{"2400"}},
		{"porcentaje", []Linea{linea(gorra, "1", "99.99", Porcentaje{n("15")})}, "0", []string{"84.99"}},

		{"2x1 con 2", []Linea{linea(gorra, "2", "1000", dosPorUno)}, "0", []string{"1000"}},
		{"2x1 con 3 cobra 2", []Linea{linea(gorra, "3", "1000", dosPorUno)}, "0", []string{"2000"}},
		{"3x2 con 7 regala 2", []Linea{linea(gorra, "7", "100", Cantidad{PromocionID: promo1, Lleva: 3, Paga: 2})}, "0", []string{"500"}},
		{"la misma variante en dos líneas cuenta junta",
			[]Linea{linea(gorra, "1", "1000", dosPorUno), linea(gorra, "1", "1000", dosPorUno)}, "0", []string{"0", "1000"}},

		{"2x1 combinado regala la más barata",
			[]Linea{linea(remeraS, "1", "1000", combinado), linea(remeraM, "1", "800", combinado)}, "0", []string{"1000", "0"}},
		{"2x1 combinado regala la más cara",
			[]Linea{linea(remeraS, "1", "1000", caras), linea(remeraM, "1", "800", caras)}, "0", []string{"0", "800"}},
		{"2x1 combinado con 4 regala 2, repartidas",
			[]Linea{linea(remeraS, "1", "500", combinado), linea(remeraM, "3", "800", combinado)}, "0", []string{"0", "1600"}},
		{"dos promociones distintas no se mezclan",
			[]Linea{linea(remeraS, "2", "1000", combinado), linea(gorra, "2", "300", otra)}, "0", []string{"1000", "300"}},

		{"medio de pago", []Linea{linea(gorra, "1", "1000", nil)}, "10", []string{"900"}},
		{"medio de pago solo donde no hay otro descuento",
			[]Linea{linea(gorra, "1", "1000", nil), linea(remeraS, "1", "1000", Porcentaje{n("20")}), linea(remeraM, "1", "1000", PrecioManual{n("950")})},
			"10", []string{"900", "800", "950"}},
		// 10% de 100 = 10, entre tres iguales: 3,33 + 3,34 + 3,33.
		{"medio de pago que no divide justo",
			[]Linea{linea(gorra, "1", "33.34", nil), linea(remeraS, "1", "33.33", nil), linea(remeraM, "1", "33.33", nil)},
			"10", []string{"30.01", "29.99", "30"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			totales, err := Totales(c.lineas, n(c.medio))
			if err != nil {
				t.Fatal(err)
			}
			for i, esperado := range c.esperados {
				if !totales[i].Equal(n(esperado)) {
					t.Errorf("línea %d = %s, se esperaba %s", i, totales[i], esperado)
				}
			}
		})
	}
}

func TestTotalesRechaza(t *testing.T) {
	combinado := Cantidad{PromocionID: promo1, Lleva: 2, Paga: 1, Combina: true}
	separado := Cantidad{PromocionID: promo1, Lleva: 2, Paga: 1}
	casos := map[string]struct {
		lineas   []Linea
		medio    string
		esperado error
	}{
		"2x1 con una unidad": {[]Linea{linea(gorra, "1", "10", combinado)}, "0", ErrPromocionNoAlcanza},
		"2x1 sin combinar, con dos variantes": {
			[]Linea{linea(remeraS, "1", "10", separado), linea(remeraM, "1", "10", separado)}, "0", ErrPromocionNoAlcanza},
		"cantidad cero":          {[]Linea{linea(gorra, "0", "10", nil)}, "0", errDatosInvalidos},
		"cantidad negativa":      {[]Linea{linea(gorra, "-1", "10", nil)}, "0", errDatosInvalidos},
		"precio manual negativo": {[]Linea{linea(gorra, "1", "10", PrecioManual{n("-1")})}, "0", errDatosInvalidos},
		"más de 100%":            {[]Linea{linea(gorra, "1", "10", Porcentaje{n("101")})}, "0", errDatosInvalidos},
		"medio de pago negativo": {[]Linea{linea(gorra, "1", "10", nil)}, "-5", errDatosInvalidos},
		"llevá 0":                {[]Linea{linea(gorra, "1", "10", Cantidad{PromocionID: promo1})}, "0", errDatosInvalidos},
		"llevá 2, pagá 3":        {[]Linea{linea(gorra, "4", "10", Cantidad{PromocionID: promo1, Lleva: 2, Paga: 3})}, "0", errDatosInvalidos},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			if _, err := Totales(c.lineas, n(c.medio)); !errors.Is(err, c.esperado) {
				t.Errorf("error = %v, se esperaba %v", err, c.esperado)
			}
		})
	}
}

// Con ventas al azar: el reparto suma exacto, ninguna línea queda negativa ni
// se aleja más de un centavo, y el orden de carga no cambia el total.
func TestTotalesConVentasAlAzar(t *testing.T) {
	azar := rand.New(rand.NewPCG(1, 2)) // semilla fija: si falla, se repite igual
	centavo := n("0.01")
	for range 3000 {
		pct := decimal.NewFromInt(azar.Int64N(101))
		lineas := make([]Linea, 1+azar.IntN(40))
		bruto := decimal.Zero
		for i := range lineas {
			var id uuid.UUID
			id[15] = byte(i)
			lineas[i] = Linea{VarianteID: id, Cantidad: decimal.NewFromInt(1), PrecioLista: decimal.New(azar.Int64N(500), -2)}
			bruto = bruto.Add(lineas[i].PrecioLista)
		}
		totales, err := Totales(lineas, pct)
		if err != nil {
			t.Fatal(err)
		}
		suma := decimal.Zero
		for i, total := range totales {
			suma = suma.Add(total)
			justo := lineas[i].PrecioLista.Mul(cien.Sub(pct)).Div(cien)
			if total.IsNegative() || total.Sub(justo).Abs().GreaterThan(centavo) {
				t.Fatalf("línea de %s con %s%%: %s, le tocaba %s", lineas[i].PrecioLista, pct, total, justo)
			}
		}
		if esperado := bruto.Sub(porciento(bruto, pct)); !suma.Equal(esperado) {
			t.Fatalf("suma %s, se esperaba %s", suma, esperado)
		}

		promo := Cantidad{PromocionID: promo1, Lleva: 3, Paga: 2, Combina: true}
		if len(lineas) < 3 {
			continue
		}
		for i := range lineas {
			lineas[i].Descuento = promo
		}
		alReves := slices.Clone(lineas)
		slices.Reverse(alReves)
		a, err1 := Totales(lineas, decimal.Zero)
		b, err2 := Totales(alReves, decimal.Zero)
		if err := errors.Join(err1, err2); err != nil {
			t.Fatal(err)
		}
		slices.Reverse(b)
		if !slices.EqualFunc(a, b, decimal.Decimal.Equal) {
			t.Fatalf("cambia según el orden de carga: %v y %v", a, b)
		}
	}
}
