package inventario

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// maxFilas es cuántas filas puede tener una planilla (CU-07).
const maxFilas = 5000

var (
	errPlanillaVacia = problema.Nuevo(http.StatusUnprocessableEntity, "planilla_vacia",
		"el archivo no tiene productos: la primera fila son los títulos y abajo va un producto por fila")
	errMuchasFilas = problema.Nuevo(http.StatusUnprocessableEntity, "demasiadas_filas",
		"el archivo tiene más de 5.000 filas: dividilo en varios")
	errCaracteres = problema.Nuevo(http.StatusUnprocessableEntity, "planilla_ilegible",
		"el archivo tiene letras que no se entienden: guardalo como «CSV UTF-8» y volvé a subirlo")
)

var (
	columnasDePlanilla = []string{"producto", "categoria", "unidad", "descripcion", "atributo1", "valor1", "atributo2", "valor2",
		"atributo3", "valor3", "sku", "codigo_barras", "precio", "costo", "cantidad"}
	columnasObligatorias = []string{"producto", "categoria", "precio", "costo", "cantidad"}
)

// filaDePlanilla es una fila, con sus celdas por título.
type filaDePlanilla struct {
	Numero  int // como se ve en la planilla: la 1 son los títulos
	celdas  []string
	titulos []string
}

// celda devuelve lo que hay en esa columna, sin espacios sobrantes. Es "" si la
// planilla no tiene la columna, o si la fila es más corta.
func (f filaDePlanilla) celda(columna string) string {
	i := slices.Index(f.titulos, columna)
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(elemento(f.celdas, i))
}

// leerPlanilla separa el archivo en filas. Lo que está mal en una fila lo anota
// y sigue con la próxima, para informar todo junto.
func leerPlanilla(texto string, errores *erroresDePlanilla) ([]filaDePlanilla, error) {
	// U+FFFD es lo que queda de una letra que no era UTF-8, y Postgres no guarda
	// el carácter nulo.
	if strings.ContainsAny(texto, "\uFFFD\x00") {
		return nil, errCaracteres
	}
	texto = strings.TrimPrefix(texto, "\uFEFF") // Excel lo agrega adelante de todo

	lector := csv.NewReader(strings.NewReader(texto))
	lector.Comma = separador(texto)
	lector.FieldsPerRecord = -1 // Excel no completa las celdas vacías del final

	var (
		filas   []filaDePlanilla
		titulos []string
		// Una celda puede tener varios renglones: en el archivo ocupa varias
		// líneas, y en la planilla es una sola fila.
		lineasDeMas int
	)
	for {
		celdas, err := lector.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var mal *csv.ParseError
		if errors.As(err, &mal) {
			errores.anotar(mal.StartLine-lineasDeMas, "", `hay una comilla (") suelta o sin cerrar: borrala, o escribila dos veces ("") dentro de un texto entre comillas`)
			lineasDeMas += mal.Line - mal.StartLine
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("leer el CSV: %w", err)
		}
		linea, _ := lector.FieldPos(0)
		fila := filaDePlanilla{Numero: linea - lineasDeMas, celdas: celdas, titulos: titulos}
		for _, c := range celdas {
			lineasDeMas += strings.Count(c, "\n")
		}
		if titulos == nil {
			titulos = leerTitulos(fila.Numero, celdas, errores)
			if errores.total > 0 {
				return nil, nil // sin los títulos no se sabe qué es cada celda
			}
			continue
		}
		if !slices.ContainsFunc(celdas, func(c string) bool { return strings.TrimSpace(c) != "" }) {
			continue // Excel guarda filas vacías si alguna vez tuvieron algo
		}
		if len(filas) == maxFilas {
			return nil, errMuchasFilas
		}
		for i, c := range celdas {
			if elemento(titulos, i) == "" && strings.TrimSpace(c) != "" {
				errores.anotar(fila.Numero, "", "hay más celdas que títulos: si un número o un texto tiene una coma, ponelo entre comillas")
				break
			}
		}
		filas = append(filas, fila)
	}
	if len(filas) == 0 && errores.total == 0 {
		return nil, errPlanillaVacia
	}
	return filas, nil
}

// separador mira la primera fila: los títulos no tienen comas ni punto y coma. En
// español, Excel separa con punto y coma porque la coma es de los decimales.
func separador(texto string) rune {
	titulos, _, _ := strings.Cut(strings.TrimLeft(texto, "\r\n"), "\n")
	if strings.Count(titulos, ";") > strings.Count(titulos, ",") {
		return ';'
	}
	return ','
}

// leerTitulos devuelve los títulos como los conocemos, en su orden. Uno
// desconocido es un error: ignorarlo sería perder datos sin avisar.
func leerTitulos(fila int, celdas []string, errores *erroresDePlanilla) []string {
	titulos := make([]string, 0, len(celdas))
	for _, celda := range celdas {
		titulo := sinAcentos.Replace(strings.ToLower(strings.TrimSpace(celda)))
		titulo = strings.ReplaceAll(titulo, " ", "_")
		switch {
		case titulo == "":
		case !slices.Contains(columnasDePlanilla, titulo):
			errores.anotar(fila, celda, "no conocemos esta columna: borrala, o usá uno de estos títulos: "+strings.Join(columnasDePlanilla, ", "))
		case slices.Contains(titulos, titulo):
			errores.anotar(fila, titulo, "esta columna está dos veces: dejá una sola")
		}
		titulos = append(titulos, titulo)
	}
	for _, c := range columnasObligatorias {
		if !slices.Contains(titulos, c) {
			errores.anotar(fila, c, "falta esta columna")
		}
	}
	return titulos
}

// El último es un acento suelto: algunas computadoras guardan "ó" como dos
// caracteres.
var sinAcentos = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "\u0301", "")

var (
	numeroSimple = regexp.MustCompile(`^\d+([.,]\d+)?$`)
	// 1.234,56 y 1.234.567: el punto separa los miles y la coma, los decimales.
	numeroConPuntos = regexp.MustCompile(`^[1-9]\d{0,2}(\.\d{3})+(,\d+)?$`)
	// 1,234.56 y 1,234,567: al revés, como lo guarda un Excel en inglés.
	numeroConComas = regexp.MustCompile(`^[1-9]\d{0,2}(,\d{3})+\.\d+$|^[1-9]\d{0,2}(,\d{3}){2,}$`)
	// 1.234 puede ser mil doscientos treinta y cuatro, o uno con 234 milésimos.
	numeroDudoso = regexp.MustCompile(`^[1-9]\d{0,2}\.\d{3}$`)
	// 15,000 es quince mil en un Excel en inglés, y quince en uno en español.
	numeroDudosoConComa = regexp.MustCompile(`^[1-9]\d{0,2},\d{3}$`)
	// 7,79E+12 es lo que guarda Excel de un código de barras largo.
	codigoRoto = regexp.MustCompile(`^\d([.,]\d+)?[eE]\+\d+$`)
)

// leerNumero entiende un número escrito a mano o por Excel. Si no se puede,
// devuelve qué está mal.
func leerNumero(texto string, enteros, decimales int32) (n decimal.Decimal, mal string) {
	texto = strings.NewReplacer("$", "", " ", "", "\u00a0", "").Replace(texto)
	original := texto
	switch {
	// Con dos decimales a lo sumo, como un precio, la única lectura posible es la
	// de los miles. Con tres o más hay dos, y elegir la equivocada multiplicaría
	// un costo por mil.
	case decimales >= 3 && numeroDudoso.MatchString(texto):
		return n, dosFormas(texto, strings.ReplaceAll(texto, ".", ""), otrosDecimales(strings.ReplaceAll(texto, ".", ",")))
	case numeroConPuntos.MatchString(texto):
		texto = strings.ReplaceAll(strings.ReplaceAll(texto, ".", ""), ",", ".")
	case numeroConComas.MatchString(texto):
		texto = strings.ReplaceAll(texto, ",", "")
	case numeroSimple.MatchString(texto):
		texto = strings.ReplaceAll(texto, ",", ".")
	default:
		return n, "tiene que ser un número, sin signo ni letras, como 1234,56"
	}
	parteEntera, _, _ := strings.Cut(texto, ".")
	if len(strings.TrimLeft(parteEntera, "0")) > int(enteros) {
		return n, "es demasiado grande"
	}
	n, err := decimal.NewFromString(texto)
	if err != nil {
		return n, "no es un número"
	}
	if !n.Equal(n.Round(decimales)) {
		return n, fmt.Sprintf("puede tener hasta %d decimales", decimales)
	}
	// Una cantidad sí se escribe con tres decimales: 1,250 kg. Un precio o un costo,
	// casi nunca: ahí es más probable que la coma separe los miles.
	if decimales != 3 && numeroDudosoConComa.MatchString(original) {
		return n, dosFormas(original, strings.ReplaceAll(original, ",", ""), otrosDecimales(original))
	}
	return n, ""
}

func dosFormas(texto, una, otra string) string {
	return fmt.Sprintf("%s se puede leer de dos formas: escribilo %s o %s", texto, una, otra)
}

// otrosDecimales escribe el mismo número de modo que la coma no se pueda tomar
// por la de los miles: 9,500 como 9,5 y 9,125 como 9,1250.
func otrosDecimales(texto string) string {
	corto := strings.TrimSuffix(strings.TrimRight(texto, "0"), ",")
	if corto != texto {
		return corto
	}
	return texto + "0"
}

// maxErrores es cuántos se devuelven. El total se informa igual.
const maxErrores = 200

type erroresDePlanilla struct {
	lista []contrato.ErrorDeFila
	total int
}

func (e *erroresDePlanilla) anotar(fila int, columna, detalle string) {
	e.total++
	if len(e.lista) < maxErrores {
		e.lista = append(e.lista, contrato.ErrorDeFila{Fila: fila, Columna: columna, Detalle: detalle})
	}
}
