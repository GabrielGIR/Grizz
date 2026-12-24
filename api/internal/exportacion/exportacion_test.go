package exportacion

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/administracion/negociotest"
	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// exportar hace el pedido y devuelve cada archivo del zip por su nombre.
func exportar(t *testing.T, base *dbtest.Base, quien auth.Identidad, negocioID uuid.UUID) (map[string]string, error) {
	t.Helper()
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	m := &Manejador{Acceso: &acceso.Guardia{BD: bd}}

	r, err := m.ExportarDatos(auth.ConIdentidad(t.Context(), quien), contrato.ExportarDatosRequestObject{
		Params: contrato.ExportarDatosParams{XNegocioId: negocioID},
	})
	if err != nil {
		return nil, err
	}
	respuesta := httptest.NewRecorder()
	if err := r.VisitExportarDatosResponse(respuesta); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(respuesta.Body.Bytes()), int64(respuesta.Body.Len()))
	if err != nil {
		t.Fatalf("lo que llega no es un zip: %v", err)
	}
	contenido := map[string]string{}
	for _, f := range z.File {
		w, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		texto, err := io.ReadAll(w)
		if err != nil {
			t.Fatal(err)
		}
		contenido[f.Name] = string(texto)
	}
	return contenido, nil
}

// leer interpreta un .csv: devuelve las columnas y las filas.
func leer(t *testing.T, texto string) (columnas []string, filas []map[string]string) {
	t.Helper()
	texto, ok := strings.CutPrefix(texto, bom)
	if !ok {
		t.Fatal("le falta el BOM: Excel mostraría mal los acentos")
	}
	lector := csv.NewReader(strings.NewReader(texto))
	lector.Comma = ';'
	todo, err := lector.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, valores := range todo[1:] {
		fila := map[string]string{}
		for i, v := range valores {
			fila[todo[0][i]] = v
		}
		filas = append(filas, fila)
	}
	return todo[0], filas
}

func TestExportarDatos(t *testing.T) {
	base := dbtest.Nueva(t)
	a, b := base.CrearNegocio(t), base.CrearNegocio(t)
	datos := negociotest.Llenar(t, base, a)
	deB := negociotest.Llenar(t, base, b)
	// Con una membresía en B, RLS le deja ver algo de B desde A: solo lo evita el
	// filtro por negocio de cada consulta.
	base.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por)
		VALUES ($1, $2, $3, 'empleado', $4, $5)`, dbtest.NuevoID(t), b.ID, a.DuenoID, deB.SucursalID, b.DuenoID)

	zip, err := exportar(t, base, a.Dueno, a.ID)
	if err != nil {
		t.Fatal(err)
	}

	esperados := []string{"negocio", "usuarios", "ventas_detalle"}
	esperados = append(esperados, negociotest.Tablas(t, base)...)
	if len(zip) != len(esperados)+1 {
		t.Errorf("el zip trae %d archivos, se esperaban %d y el LEEME", len(zip), len(esperados))
	}
	for _, nombre := range esperados {
		texto, ok := zip[nombre+".csv"]
		if !ok {
			t.Errorf("falta %s.csv", nombre)
			continue
		}
		columnas, filas := leer(t, texto)
		if len(filas) == 0 {
			t.Errorf("%s.csv no tiene filas", nombre)
		}
		for _, interna := range internas {
			if slices.Contains(columnas, interna) {
				t.Errorf("%s.csv trae la columna interna %s", nombre, interna)
			}
		}
		if !strings.Contains(zip["LEEME.txt"], nombre+".csv") {
			t.Errorf("el LEEME no explica %s.csv", nombre)
		}
	}

	t.Run("una fila de ventas_detalle", func(t *testing.T) {
		_, filas := leer(t, zip["ventas_detalle.csv"])
		if len(filas) != 1 {
			t.Fatalf("hay %d filas", len(filas))
		}
		for columna, valor := range map[string]string{
			"comprobante": acceso.Comprobante(1, 1),
			"fecha":       "2026-10-31", // en UTC ya es noviembre
			"hora":        "23:30",
			"sucursal":    "Centro", "vendedor": "Persona de prueba", "producto": "Casco integral · M",
			// Con coma, como los entiende un Excel en español.
			"cantidad": "2,000", "precio_lista": "1500,00", "precio_cobrado": "1350,00", "promocion": "Liquidación",
			"importe": "2700,00", "descuento_medio_pago": "0,00", "total": "2700,00",
			"costo_unitario": "900,5000", "costo_total": "1801,00", "anulada": "no",
		} {
			if filas[0][columna] != valor {
				t.Errorf("%s = %q, se esperaba %q", columna, filas[0][columna], valor)
			}
		}
	})
	t.Run("las tablas crudas van en UTC", func(t *testing.T) {
		if _, filas := leer(t, zip["ventas.csv"]); filas[0]["creado_en"] != "2026-11-01T02:30:00Z" || filas[0]["id"] != datos.VentaID.String() {
			t.Errorf("la venta salió %v", filas[0])
		}
		if _, filas := leer(t, zip["productos.csv"]); filas[0]["atributos"] != "Talle" {
			t.Errorf("los atributos salieron %q", filas[0]["atributos"])
		}
	})
	t.Run("nada del otro negocio", func(t *testing.T) {
		ajenos := idsDe(t, base, b.ID)
		ajenos = append(ajenos, b.Dueno.Email)
		for nombre, texto := range zip {
			for _, ajeno := range ajenos {
				// El dueño de A también trabaja en B: su propio ID sí puede estar.
				if ajeno != a.DuenoID.String() && strings.Contains(texto, ajeno) {
					t.Errorf("%s trae %s, que es del otro negocio", nombre, ajeno)
				}
			}
		}
	})
}

// idsDe junta todos los UUID que aparecen en las filas de un negocio.
func idsDe(t *testing.T, base *dbtest.Base, negocioID uuid.UUID) []string {
	t.Helper()
	var ids []string
	for _, tabla := range negociotest.Tablas(t, base) {
		filas, err := base.Admin.Query(t.Context(), `SELECT (regexp_matches(t::text, '[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}', 'g'))[1]
			FROM `+pgx.Identifier{tabla}.Sanitize()+` t WHERE negocio_id = $1`, negocioID)
		if err != nil {
			t.Fatal(err)
		}
		deTabla, err := pgx.CollectRows(filas, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, deTabla...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func TestQuienPuedeExportar(t *testing.T) {
	base := dbtest.Nueva(t)
	n := base.CrearNegocio(t)
	centro := n.CrearSucursal(t, "Centro")
	_, encargado := n.CrearMiembro(t, "encargado", centro)
	_, empleado := n.CrearMiembro(t, "empleado", centro)
	ajeno := base.CrearNegocio(t).Dueno

	conPlan, vencido, conBaja := base.CrearNegocio(t), base.CrearNegocio(t), base.CrearNegocio(t)
	conPlan.Contratar(t, "basico", 1)
	vencido.Vencer(t, 100)
	base.Ejecutar(t, `UPDATE negocios SET baja_solicitada_en = now() WHERE id = $1`, conBaja.ID)

	for _, c := range []struct {
		nombre  string
		quien   auth.Identidad
		negocio uuid.UUID
		err     error
	}{
		{"el dueño, en la prueba", n.Dueno, n.ID, nil},
		{"el dueño, con el plan más chico", conPlan.Dueno, conPlan.ID, nil},
		{"el dueño, vencido", vencido.Dueno, vencido.ID, nil},
		{"el dueño, con la baja pedida", conBaja.Dueno, conBaja.ID, nil},
		{"un encargado", encargado, n.ID, acceso.ErrRol},
		{"un empleado", empleado, n.ID, acceso.ErrRol},
		{"el dueño de otro negocio", ajeno, n.ID, db.ErrSinAcceso},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			if _, err := exportar(t, base, c.quien, c.negocio); !errors.Is(err, c.err) {
				t.Errorf("error = %v, se esperaba %v", err, c.err)
			}
		})
	}
}

// internas son las columnas que no se exportan nunca.
var internas = []string{"negocio_id", "hash_pedido", "token_hash"}

// Quien suma una tabla o una columna tiene que decidir si se exporta (y agregarla
// a tablas) o si es interna.
func TestNoFaltaNingunaTablaNiColumna(t *testing.T) {
	base := dbtest.Nueva(t)
	exportadas := map[string][]string{"negocios": columnasDe(negocio)}
	for _, tb := range tablas {
		exportadas[tb.nombre] = strings.Split(tb.columnas, ", ")
	}
	enLaBase := append(negociotest.Tablas(t, base), "negocios")

	for _, nombre := range enLaBase {
		filas, err := base.Admin.Query(t.Context(), `SELECT column_name::text FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1`, nombre)
		if err != nil {
			t.Fatal(err)
		}
		columnas, err := pgx.CollectRows(filas, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		for _, columna := range columnas {
			if !slices.Contains(internas, columna) && !slices.Contains(exportadas[nombre], columna) {
				t.Errorf("%s.%s no se exporta: sumala a tablas, o a internas si no es para el dueño", nombre, columna)
			}
		}
	}
	for nombre := range exportadas {
		if !slices.Contains(enLaBase, nombre) {
			t.Errorf("se exporta %s, que no tiene negocio_id", nombre)
		}
	}
}

// columnasDe lee las columnas de un SELECT simple.
func columnasDe(sql string) []string {
	lista, _, _ := strings.Cut(strings.TrimPrefix(sql, "SELECT "), "FROM")
	return strings.Split(strings.Join(strings.Fields(lista), " "), ", ")
}

func TestLasFormulasSeDesactivan(t *testing.T) {
	for texto, esperado := range map[string]string{
		"=1+1":      "'=1+1",
		"+54 11":    "'+54 11",
		"-5% off":   "'-5% off",
		"@SUM(A1)":  "'@SUM(A1)",
		"\t=1+1":    "'\t=1+1",
		"\r=1+1":    "'\r=1+1",
		"Casco = M": "Casco = M",
		"ñandú":     "ñandú",
		"":          "",
	} {
		if got := sinFormula(texto); got != esperado {
			t.Errorf("sinFormula(%q) = %q, se esperaba %q", texto, got, esperado)
		}
	}

	// De punta a punta: en un texto, en una lista y en un número negativo.
	base := dbtest.Nueva(t)
	n := base.CrearNegocio(t)
	negociotest.Llenar(t, base, n) // tiene un ajuste de -2
	formula := `=HYPERLINK("http://malo.example","Ver")`
	n.CrearProducto(t, formula, "-XL")
	n.CrearProducto(t, "Casco;=1+1") // el separador no puede partir el texto en dos celdas

	zip, err := exportar(t, base, n.Dueno, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, filas := leer(t, zip["productos.csv"]); filas[1]["nombre"] != "'"+formula {
		t.Errorf("el nombre salió %q", filas[1]["nombre"])
	}
	if !strings.Contains(zip["productos.csv"], `;"Casco;=1+1";`) {
		t.Error("un punto y coma adentro de un nombre sale sin comillas")
	}
	if _, filas := leer(t, zip["variantes.csv"]); filas[1]["valores"] != "'-XL" {
		t.Errorf("el talle salió %q", filas[1]["valores"])
	}
	if _, filas := leer(t, zip["ajustes.csv"]); filas[0]["cantidad"] != "-2,000" {
		t.Errorf("la cantidad salió %q: un número no se toca", filas[0]["cantidad"])
	}
}

// Es preferible un error claro a un archivo que Lambda corta por la mitad.
func TestDemasiadosDatos(t *testing.T) {
	base := dbtest.Nueva(t)
	n := base.CrearNegocio(t)
	negociotest.Llenar(t, base, n)
	azar := make([]byte, maxZip) // lo que es al azar no se comprime
	if _, err := rand.Read(azar); err != nil {
		t.Fatal(err)
	}
	base.Ejecutar(t, `INSERT INTO gastos (id, negocio_id, categoria_id, fecha, descripcion, monto, hash_pedido, creado_por)
		SELECT $1, $2, id, '2026-10-31', $3, 1, '\x01', $4 FROM gasto_categorias WHERE negocio_id = $2`,
		dbtest.NuevoID(t), n.ID, base64.StdEncoding.EncodeToString(azar), n.DuenoID)

	if _, err := exportar(t, base, n.Dueno, n.ID); !errors.Is(err, errMuyGrande) {
		t.Errorf("error = %v, se esperaba errMuyGrande", err)
	}
}
