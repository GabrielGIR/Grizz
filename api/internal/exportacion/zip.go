package exportacion

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
)

// bom le dice a Excel que el archivo es UTF-8. Sin él, los acentos salen mal.
const bom = "\ufeff"

// Escribir exporta un negocio sin el tope de la descarga, para grizz-admin: es lo
// que recibe quien tiene demasiados datos para bajarlos desde la app. No mira
// quién lo pide.
func Escribir(ctx context.Context, tx pgx.Tx, destino io.Writer, negocioID uuid.UUID, zona *time.Location, ahora time.Time) error {
	return escribirZip(ctx, tx, destino, acceso.Actor{Membresia: db.Membresia{NegocioID: negocioID}, Zona: zona, Ahora: ahora})
}

// escribirZip exporta el negocio del actor. Cada fila va de la base al zip sin
// pasar por una lista: en memoria queda solo lo ya comprimido.
func escribirZip(ctx context.Context, tx pgx.Tx, destino io.Writer, a acceso.Actor) error {
	z := zip.NewWriter(destino)
	crear := func(nombre string) (io.Writer, error) {
		w, err := z.CreateHeader(&zip.FileHeader{Name: nombre, Method: zip.Deflate, Modified: a.Ahora.In(a.Zona)})
		if err != nil {
			return nil, fmt.Errorf("crear %s: %w", nombre, err)
		}
		return w, nil
	}

	lista := archivos(a)
	leeme, err := crear("LEEME.txt")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(leeme, bom+textoLeeme(lista, a)); err != nil {
		return fmt.Errorf("escribir el LEEME: %w", err)
	}
	for _, f := range lista {
		w, err := crear(f.nombre + ".csv")
		if err != nil {
			return err
		}
		if err := escribirCSV(ctx, tx, w, f); err != nil {
			return fmt.Errorf("exportar %s: %w", f.nombre, err)
		}
	}
	if err := z.Close(); err != nil {
		return fmt.Errorf("cerrar el zip: %w", err)
	}
	return nil
}

func textoLeeme(lista []archivo, a acceso.Actor) string {
	var t strings.Builder
	fmt.Fprintf(&t, `Datos de tu negocio en Grizz, exportados el %s.

Cada archivo .csv es una tabla. Están escritos como los espera un Excel en español:
las columnas separadas con punto y coma, y los decimales con coma. Si al abrir uno
ves todo en una sola columna, usá Datos > Desde texto/CSV y elegí esos separadores.

`, a.Ahora.In(a.Zona).Format("02/01/2006 15:04"))
	for _, f := range lista {
		fmt.Fprintf(&t, "%s.csv: %s\n", f.nombre, f.que)
	}
	t.WriteString(`
- Los archivos se relacionan por sus ID: el venta_id de venta_lineas.csv es el id
  de ventas.csv, y creado_por es un id de usuarios.csv.
- Las fechas de ventas_detalle.csv son las de tu negocio. Las demás van en hora
  universal (UTC): en Argentina son 3 horas menos.
- Un texto que empieza con = + - o @ lleva un ' adelante, para que la planilla no
  lo tome como una fórmula.
`)
	return t.String()
}

// escribirCSV corre la consulta y escribe una fila por resultado, con los nombres
// de las columnas arriba.
func escribirCSV(ctx context.Context, tx pgx.Tx, destino io.Writer, f archivo) error {
	ctx, cancelar := context.WithCancel(ctx)
	// Pedirle los valores como texto evita convertirlos: un numeric llega como
	// "1500.00" y se copia, sin pasar por un tipo de Go que lo redondee.
	args := append([]any{pgx.QueryResultFormats{pgx.TextFormatCode}}, f.args...)
	filas, err := tx.Query(ctx, f.sql, args...)
	if err != nil {
		cancelar()
		return fmt.Errorf("consultar: %w", err)
	}
	// Se cancela antes de cerrar (los defer corren al revés): si algo falló en el
	// medio, Close no se queda leyendo las miles de filas que faltaban.
	defer filas.Close()
	defer cancelar()

	if _, err := io.WriteString(destino, bom); err != nil {
		return err
	}
	w := csv.NewWriter(destino)
	// El separador de un Excel en español. Con coma, un texto con punto y coma se
	// partiría en dos celdas, y la segunda podría ser una fórmula (CU-23).
	w.Comma = ';'
	columnas := filas.FieldDescriptions()
	fila := make([]string, len(columnas)) // se reusa: csv la copia al escribir
	for i, c := range columnas {
		fila[i] = c.Name
	}
	if err := w.Write(fila); err != nil {
		return err
	}
	tipos := tx.Conn().TypeMap()
	for filas.Next() {
		for i, crudo := range filas.RawValues() {
			if fila[i], err = celda(tipos, columnas[i], crudo); err != nil {
				return fmt.Errorf("leer %s: %w", columnas[i].Name, err)
			}
		}
		if err := w.Write(fila); err != nil {
			return err
		}
	}
	if err := filas.Err(); err != nil {
		return fmt.Errorf("leer las filas: %w", err)
	}
	w.Flush()
	return w.Error()
}

// celda convierte un valor, que Postgres ya mandó como texto, en lo que va al CSV.
func celda(tipos *pgtype.Map, c pgconn.FieldDescription, crudo []byte) (string, error) {
	if crudo == nil {
		return "", nil // NULL
	}
	switch c.DataTypeOID {
	case pgtype.Int4OID, pgtype.Int8OID, pgtype.NumericOID: // un -5 es un número, no una fórmula
		// Con coma: en un Excel en español, "1.500" (un kilo y medio) son mil quinientos.
		return strings.Replace(string(crudo), ".", ",", 1), nil
	case pgtype.BoolOID:
		if string(crudo) == "t" {
			return "sí", nil
		}
		return "no", nil
	case pgtype.TimestamptzOID:
		var t time.Time
		err := tipos.Scan(c.DataTypeOID, c.Format, crudo, &t)
		return t.UTC().Format(time.RFC3339), err
	case pgtype.TextArrayOID:
		var valores []string
		err := tipos.Scan(c.DataTypeOID, c.Format, crudo, &valores)
		return sinFormula(strings.Join(valores, " | ")), err
	default:
		// Un tipo que no está arriba se trata como texto: es lo seguro.
		return sinFormula(string(crudo)), nil
	}
}

// sinFormula desactiva un texto que Excel ejecutaría al abrir el archivo, como el
// nombre de un producto que empieza con "=" (OWASP, CSV Injection; CU-23).
func sinFormula(texto string) string {
	if texto != "" && strings.ContainsRune("=+-@\t\r", rune(texto[0])) {
		return "'" + texto
	}
	return texto
}
