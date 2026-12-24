package inventario

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestLeerNumero(t *testing.T) {
	casos := []struct {
		texto     string
		decimales int32
		esperado  string // el número, o parte de lo que está mal
	}{
		{"1234", 2, "1234"},
		{"1234.56", 2, "1234.56"},
		{"1234,56", 2, "1234.56"},
		{"1.234,56", 2, "1234.56"},
		{"1,234.56", 2, "1234.56"},
		{"12.345.678", 2, "12345678"},
		{"1,234,567", 2, "1234567"},
		{"$ 1.234,50", 2, "1234.5"},
		{"$\u00a01.234", 2, "1234"}, // Excel usa un espacio que no se corta
		{"0,5", 2, "0.5"},
		{"0", 4, "0"},
		{"007", 3, "7"},
		{"5.10000", 4, "5.1"},
		{"15.000", 2, "15000"}, // un precio no tiene tres decimales
		{"15.000", 4, "dos formas: escribilo 15000 o 15"},
		// Un Excel en inglés guarda así quince mil. Leerlo como 15 dividiría el precio
		// por mil sin que nadie se entere.
		{"15,000", 2, "dos formas: escribilo 15000 o 15"},
		{"9,500", 4, "dos formas: escribilo 9500 o 9,5"},
		{"9,125", 4, "dos formas: escribilo 9125 o 9,1250"},
		{"9,1250", 4, "9.125"},
		{"1.250", 3, "dos formas"},
		{"1,250", 3, "1.25"}, // la coma sola siempre es de los decimales
		{"0.250", 3, "0.25"},
		{"15.000,00", 4, "15000"},
		{"5123.4567", 4, "5123.4567"},
		{"1,234", 2, "hasta 2 decimales"},
		{"0.12345", 4, "hasta 4 decimales"},
		{"-5", 2, "tiene que ser un número"},
		{"diez", 2, "tiene que ser un número"},
		{"1.23.4", 2, "tiene que ser un número"},
		{"1e5", 2, "tiene que ser un número"},
		{".5", 2, "tiene que ser un número"},
		{"9999999", 2, "demasiado grande"},
		{strings.Repeat("9", 100_000), 2, "demasiado grande"},
	}
	for _, c := range casos {
		n, mal := leerNumero(c.texto, 6, c.decimales)
		if c.texto == "12.345.678" || c.texto == "1,234,567" {
			n, mal = leerNumero(c.texto, 8, c.decimales)
		}
		if mal == "" && n.String() != c.esperado || mal != "" && !strings.Contains(mal, c.esperado) {
			t.Errorf("%.20s con %d decimales = %s, %q; se esperaba %q", c.texto, c.decimales, n, mal, c.esperado)
		}
	}
}

// Los precios se redondean una sola vez, al final, y siempre al más cercano.
func TestCuentasDePrecios(t *testing.T) {
	d := decimal.RequireFromString
	casos := []struct{ salio, esperado string }{
		{precioAumentado(d("1000"), d("12.7"), d("0.01")).String(), "1127"},
		{precioAumentado(d("333.33"), d("10"), d("0.01")).String(), "366.66"},
		{precioAumentado(d("0.05"), d("10"), d("0.01")).String(), "0.06"},    // 0,055: la mitad sube
		{precioAumentado(d("99.99"), d("50"), d("50")).String(), "150"},      // 149,985
		{precioAumentado(d("1249.95"), d("100"), d("100")).String(), "2500"}, // 2499,9
		{precioAumentado(d("1000"), d("-90"), d("0.01")).String(), "100"},
		{precioAumentado(d("0"), d("1000"), d("100")).String(), "0"},
		{precioSugerido(d("100"), d("30"), d("0"), d("0.01")).String(), "142.86"},
		{precioSugerido(d("100"), d("30"), d("21"), d("0.01")).String(), "172.86"}, // con IVA: 172,857
		{precioSugerido(d("100"), d("0"), d("21"), d("10")).String(), "120"},
	}
	for i, c := range casos {
		if c.salio != c.esperado {
			t.Errorf("caso %d: %s, se esperaba %s", i, c.salio, c.esperado)
		}
	}
}
