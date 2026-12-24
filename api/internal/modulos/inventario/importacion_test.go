package inventario_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func (c catalogoDePrueba) importar(t *testing.T, quien auth.Identidad, b contrato.ImportacionPedida) (contrato.ImportacionInforme, error) {
	t.Helper()
	if b.SucursalId == uuid.Nil {
		b.SucursalId = c.centro
	}
	if b.Id == uuid.Nil {
		b.Id = dbtest.NuevoID(t)
	}
	r, err := c.m.Importar(c.como(t, quien), contrato.ImportarRequestObject{Params: contrato.ImportarParams{XNegocioId: c.ID}, Body: &b})
	if err != nil {
		return contrato.ImportacionInforme{}, err
	}
	informe := contrato.ImportacionInforme(r.(contrato.Importar200JSONResponse))
	if informe.CategoriasNuevas == nil || informe.Errores == nil {
		t.Error("una lista es nil: saldría null")
	}
	return informe, nil
}

// cuanto cuenta lo que quedó guardado de la importación.
func (c catalogoDePrueba) cuanto(t *testing.T) string {
	t.Helper()
	return c.base.Valor(t, `SELECT concat_ws(' ', (SELECT count(*) FROM categorias WHERE negocio_id = $1), (SELECT count(*) FROM productos WHERE negocio_id = $1),
		(SELECT count(*) FROM variantes WHERE negocio_id = $1), (SELECT count(*) FROM precios WHERE negocio_id = $1),
		(SELECT count(*) FROM stock WHERE negocio_id = $1), (SELECT count(*) FROM movimientos_stock WHERE negocio_id = $1),
		(SELECT count(*) FROM importaciones WHERE negocio_id = $1))`, c.ID)
}

// Como la guarda un Excel en español: BOM, punto y coma, CRLF, títulos con
// acentos y en cualquier orden, y una fila vacía al final.
const planillaDeExcel = "\uFEFFCategoría;Producto;Descripción;Unidad;Atributo1;Valor1;Atributo2;Valor2;SKU;Código_barras;Precio;Costo;Cantidad\r\n" +
	"cascos;Casco integral;\"Homologado; con visor\";;Talle;M;Color;Negro;CAS-M;779001;$ 82.800,50;50000;3\r\n" +
	"Cascos;casco integral;\"Homologado; con visor\";UNIDAD;talle;L;Color;Negro;CAS-L;;82800,5;50000,1234;0\r\n" +
	"Lubricantes;Aceite suelto;;litro;;;;;;;9.500;4100,5;12,250\r\n" +
	";;;;;;;;;;;;\r\n"

func TestImportar(t *testing.T) {
	c := nuevoCatalogo(t)
	c.crearCategoria(t, "Cascos")
	pedido := contrato.ImportacionPedida{Id: dbtest.NuevoID(t), Csv: planillaDeExcel}

	// Sin confirmar, informa y no guarda.
	informe, err := c.importar(t, c.Dueno, pedido)
	if err != nil {
		t.Fatal(err)
	}
	if informe.Confirmada || informe.Filas != 3 || informe.Productos != 2 || informe.TotalErrores != 0 || strings.Join(informe.CategoriasNuevas, ",") != "Lubricantes" {
		t.Errorf("la revisión: %+v", informe)
	}
	if quedo := c.cuanto(t); quedo != "1 0 0 0 0 0 0" {
		t.Errorf("la revisión guardó algo: %s", quedo)
	}

	pedido.Confirmar = true
	for _, vez := range []string{"la primera", "el reintento"} {
		informe, err = c.importar(t, c.Dueno, pedido)
		if err != nil {
			t.Fatal(err)
		}
		if !informe.Confirmada || informe.Filas != 3 || informe.Productos != 2 || strings.Join(informe.CategoriasNuevas, ",") != "Lubricantes" {
			t.Errorf("%s: %+v", vez, informe)
		}
		if quedo := c.cuanto(t); quedo != "2 2 3 6 3 2 1" {
			t.Errorf("%s: quedaron %s", vez, quedo)
		}
	}
	fila := func(sku string) string {
		return c.base.Valor(t, `SELECT concat_ws(' ', k.nombre, p.nombre, p.unidad, p.descripcion, p.atributos, v.valores, v.codigo_barras, pr.precio, s.cantidad, s.costo_promedio, m.tipo, m.cantidad, m.costo_unitario)
			FROM variantes v JOIN productos p ON p.id = v.producto_id JOIN categorias k ON k.id = p.categoria_id
			JOIN precios pr ON pr.variante_id = v.id AND pr.sucursal_id = $2 JOIN stock s ON s.variante_id = v.id AND s.sucursal_id = $2
			LEFT JOIN movimientos_stock m ON m.variante_id = v.id AND m.documento_id = $4
			WHERE v.negocio_id = $1 AND coalesce(v.sku, '') = $3`, c.ID, c.centro, sku, pedido.Id)
	}
	for sku, esperado := range map[string]string{
		"CAS-M": "Cascos Casco integral unidad Homologado; con visor {Talle,Color} {M,Negro} 779001 82800.50 3.000 50000.0000 carga_inicial 3.000 50000.0000",
		// Sin cantidad no hay movimiento, pero el costo queda.
		"CAS-L": "Cascos Casco integral unidad Homologado; con visor {Talle,Color} {L,Negro} 82800.50 0.000 50000.1234",
		"":      "Lubricantes Aceite suelto litro  {} {} 9500.00 12.250 4100.5000 carga_inicial 12.250 4100.5000",
	} {
		if quedo := fila(sku); quedo != esperado {
			t.Errorf("SKU %q: quedó\n%s\nse esperaba\n%s", sku, quedo, esperado)
		}
	}
	c.RevisarStock(t)

	// Mismo ID, otro contenido.
	pedido.Csv += "Cascos;Otro;;;;;;;;;1;1;1\r\n"
	_, err = c.importar(t, c.Dueno, pedido)
	c.espera(t, err, "id_con_otro_contenido")
}

func TestImportarSegunQuienYPlan(t *testing.T) {
	c := nuevoCatalogo(t)
	c.Contratar(t, "basico", 1)
	planilla := func(producto string) string {
		return "producto,categoria,precio,costo,cantidad\n" + producto + ",Cascos,100,50,1\n"
	}
	_, err := c.importar(t, c.encargado, contrato.ImportacionPedida{Csv: planilla("Uno")})
	c.espera(t, err, "rol_no_permitido")
	_, err = c.importar(t, c.encargado, contrato.ImportacionPedida{Confirmar: true, Csv: planilla("Uno")})
	c.espera(t, err, "rol_no_permitido")
	_, err = c.importar(t, c.Dueno, contrato.ImportacionPedida{SucursalId: nuevoCatalogo(t).centro, Csv: planilla("Uno")})
	c.espera(t, err, "no_existe")

	// Una con errores no gasta la gratis: solo cuenta la que se guarda.
	informe, err := c.importar(t, c.Dueno, contrato.ImportacionPedida{Confirmar: true, Csv: planilla("")})
	if err != nil || informe.Confirmada || informe.TotalErrores != 1 {
		t.Errorf("confirmar con errores: %+v, %v", informe, err)
	}
	if quedo := c.cuanto(t); quedo != "0 0 0 0 0 0 0" {
		t.Errorf("con errores guardó algo: %s", quedo)
	}
	primera := contrato.ImportacionPedida{Id: dbtest.NuevoID(t), Confirmar: true, Csv: planilla("Uno")}
	informe, err = c.importar(t, c.Dueno, primera)
	if err != nil || !informe.Confirmada {
		t.Errorf("la primera: %+v, %v", informe, err)
	}
	for _, confirmar := range []bool{false, true} {
		_, err = c.importar(t, c.Dueno, contrato.ImportacionPedida{Confirmar: confirmar, Csv: planilla("Dos")})
		c.espera(t, err, "funcion_no_incluida")
	}
	// Reintentar la primera no es hacer otra.
	informe, err = c.importar(t, c.Dueno, primera)
	if err != nil || !informe.Confirmada {
		t.Errorf("reintentar la primera: %+v, %v", informe, err)
	}
	c.Contratar(t, "pro", 1)
	informe, err = c.importar(t, c.Dueno, contrato.ImportacionPedida{Confirmar: true, Csv: planilla("Dos")})
	if err != nil || !informe.Confirmada || len(informe.CategoriasNuevas) != 0 {
		t.Errorf("la segunda, en Pro: %+v, %v", informe, err)
	}
	c.Vencer(t, 1)
	_, err = c.importar(t, c.Dueno, contrato.ImportacionPedida{Csv: planilla("Tres")})
	c.espera(t, err, "solo_lectura")
}

func TestImportarConErrores(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos, archivada := c.crearCategoria(t, "Cascos"), c.crearCategoria(t, "Archivada")
	c.base.Ejecutar(t, `UPDATE categorias SET archivado_en = now() WHERE id = $1`, archivada)
	sku, codigo := "EN-USO", "779999"
	existente := unProducto(cascos, "Ya existe")
	existente.Variantes[0].Sku, existente.Variantes[0].CodigoBarras = &sku, &codigo
	if _, err := c.crearProducto(t, c.Dueno, existente); err != nil {
		t.Fatal(err)
	}

	const titulos = "producto,categoria,unidad,descripcion,atributo1,valor1,atributo2,valor2,sku,codigo_barras,precio,costo,cantidad\n"
	casos := map[string]struct {
		csv      string
		esperado string // fila, columna y parte del detalle de cada error
	}{
		"faltan columnas":         {"producto,precio,costo\nx,1,1\n", "1 categoria falta|1 cantidad falta"},
		"columna desconocida":     {"producto,categoria,presio,precio,costo,cantidad\nx,y,1,1,1,1\n", "1 presio no conocemos"},
		"columna repetida":        {"producto,categoria,precio,Precio,costo,cantidad\nx,y,1,1,1,1\n", "1 precio dos veces"},
		"todo vacío menos uno":    {titulos + ",,,a,,,,,,,,,\n", "2 producto falta|2 categoria falta|2 precio falta|2 costo falta|2 cantidad falta"},
		"números":                 {titulos + "x,y,,,,,,,,,gratis,5.000,-1\n", "2 precio número|2 costo dos formas|2 cantidad número"},
		"media unidad":            {titulos + "x,y,,,,,,,,,1,1,\"0,5\"\n", "2 cantidad entero"},
		"unidad desconocida":      {titulos + "x,y,docena,,,,,,,,1,1,1\n", "2 unidad unidad, kg"},
		"celda de más":            {titulos + "x,y,,,,,,,,,1234,56,1000,1\n", "2  más celdas que títulos"},
		"comilla suelta":          {titulos + "casco \"x,y,,,,,,,,,1,1,1\nz,y,,,,,,,,,1,1,\n", "2  comilla|3 cantidad falta"},
		"comilla sin cerrar":      {titulos + "z,y,,,,,,,,,1,1,1\n\"casco x,y,,,,,,,,,1,1,1\nw,y,,,,,,,,,1,1,1\n", "3  comilla"},
		"nombre muy largo":        {titulos + strings.Repeat("ñ", 121) + ",y,,,,,,,,,1,1,1\n", "2 producto 120"},
		"ya existe":               {titulos + "YA EXISTE,y,,,,,,,,,1,1,1\n", "2 producto ya tenés"},
		"categoría archivada":     {titulos + "x,archivada,,,,,,,,,1,1,1\n", "2 categoria archivada"},
		"códigos en uso":          {titulos + "x,y,,,,,,,EN-USO,779999,1,1,1\n", "2 sku otra variante|2 codigo_barras otra variante"},
		"código roto por Excel":   {titulos + "x,y,,,,,,,,\"7,79E+12\",1,1,1\n", "2 codigo_barras Excel"},
		"códigos repetidos":       {titulos + "x,y,,,,,,,A,B,1,1,1\nz,y,,,,,,,A,B,1,1,1\n", "3 sku fila 2|3 codigo_barras fila 2"},
		"atributo sin valor":      {titulos + "x,y,,,Talle,,,Rojo,,,1,1,1\n", "2 valor1 Talle|2 atributo2 Rojo"},
		"atributos repetidos":     {titulos + "x,y,,,Talle,M,talle,L,,,1,1,1\n", "2 atributo1 mismo nombre"},
		"la misma variante":       {titulos + "x,y,,,Talle,M,,,,,1,1,1\nX,y,,,Talle,m,,,,,1,1,1\n", "3 producto fila 2"},
		"mismo producto distinto": {titulos + "x,y,,a,Talle,M,,,,,1,1,1\nX,z,kg,b,Color,Rojo,,,,,1,1,1\n", "3 categoria fila 2|3 unidad fila 2|3 descripcion fila 2|3 atributo1 fila 2"},
		// La celda de la fila 2 ocupa dos líneas del archivo, y la línea vacía es
		// una fila más en la planilla.
		"el número de fila": {titulos + "x,y,,\"dos\nrenglones\",,,,,,,1,1,1\n\nz,y,,,,,,,,,1,1,\n", "4 cantidad falta"},
	}
	antes := c.cuanto(t)
	for nombre, caso := range casos {
		for _, confirmar := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", nombre, confirmar), func(t *testing.T) {
				informe, err := c.importar(t, c.Dueno, contrato.ImportacionPedida{Confirmar: confirmar, Csv: caso.csv})
				if err != nil {
					t.Fatal(err)
				}
				esperados := strings.Split(caso.esperado, "|")
				if informe.Confirmada || informe.TotalErrores != len(esperados) || len(informe.Errores) != len(esperados) {
					t.Fatalf("salió %+v, se esperaban %d errores", informe, len(esperados))
				}
				for i, e := range informe.Errores {
					partes := strings.SplitN(esperados[i], " ", 3)
					if fmt.Sprint(e.Fila) != partes[0] || e.Columna != partes[1] || !strings.Contains(e.Detalle, partes[2]) {
						t.Errorf("error %d: %+v, se esperaba %q", i, e, esperados[i])
					}
				}
			})
		}
	}
	if despues := c.cuanto(t); despues != antes {
		t.Errorf("con errores guardó algo: %s, y había %s", despues, antes)
	}

	for nombre, caso := range map[string]struct{ csv, codigo string }{
		"solo títulos":       {titulos, "planilla_vacia"},
		"nada":               {"\n", "planilla_vacia"},
		"no es UTF-8":        {titulos + "C\uFFFDmara,y,,,,,,,,,1,1,1\n", "planilla_ilegible"},
		"más de 5000":        {titulos + strings.Repeat("x,y,,,,,,,,,1,1,1\n", 5001), "demasiadas_filas"},
		"carácter invisible": {titulos + "x\x00,y,,,,,,,,,1,1,1\n", "planilla_ilegible"},
	} {
		t.Run(nombre, func(t *testing.T) {
			_, err := c.importar(t, c.Dueno, contrato.ImportacionPedida{Csv: caso.csv})
			c.espera(t, err, caso.codigo)
		})
	}

	informe, err := c.importar(t, c.Dueno, contrato.ImportacionPedida{Csv: titulos + strings.Repeat(",,,a,,,,,,,,,\n", 300)})
	if err != nil || len(informe.Errores) != 200 || informe.TotalErrores != 1500 || informe.Filas != 300 {
		t.Errorf("con muchos errores devolvió %d de %d, %v", len(informe.Errores), informe.TotalErrores, err)
	}
}

// El mismo pedido mandado cinco veces a la vez, y otro distinto en el medio, en un
// plan que permite una sola importación.
func TestImportarALaVez(t *testing.T) {
	c := nuevoCatalogo(t)
	c.Contratar(t, "basico", 1)
	planilla := "producto,categoria,precio,costo,cantidad\nCasco,Cascos,100,50,1\n"
	repetido := contrato.ImportacionPedida{Id: dbtest.NuevoID(t), Confirmar: true, Csv: planilla}
	var espera sync.WaitGroup
	fallas := make([]error, 5)
	for i := range fallas {
		espera.Go(func() {
			informe, err := c.importar(t, c.Dueno, repetido)
			if err == nil && (!informe.Confirmada || informe.Productos != 1) {
				err = fmt.Errorf("devolvió %+v", informe)
			}
			fallas[i] = err
		})
	}
	espera.Wait()
	for _, err := range fallas {
		c.espera(t, err, "")
	}
	if quedo := c.cuanto(t); quedo != "1 1 1 2 1 1 1" {
		t.Errorf("quedaron %s", quedo)
	}

	// Dos distintas a la vez: una sola es la primera.
	c = nuevoCatalogo(t)
	c.Contratar(t, "basico", 1)
	fallas = make([]error, 2)
	for i := range fallas {
		espera.Go(func() {
			_, fallas[i] = c.importar(t, c.Dueno, contrato.ImportacionPedida{Confirmar: true, Csv: strings.Replace(planilla, "Casco,", fmt.Sprintf("Casco %d,", i), 1)})
		})
	}
	espera.Wait()
	if fallas[0] == nil {
		fallas[0] = fallas[1]
	} else {
		c.espera(t, fallas[1], "")
	}
	c.espera(t, fallas[0], "funcion_no_incluida")
	if quedo := c.cuanto(t); quedo != "1 1 1 2 1 1 1" {
		t.Errorf("quedaron %s", quedo)
	}
}

// conCarreras dice si este test corre con el detector de carreras (-race).
var conCarreras bool

// Una planilla al límite tiene que entrar en los 25 segundos de la Lambda, que es
// bastante más lenta que una compu (ADR-0028). Con ese catálogo cargado, buscar
// tiene que seguir siendo inmediato.
func TestCatalogoGrande(t *testing.T) {
	c := nuevoCatalogo(t)
	// Recién importado, Postgres todavía no sabe que las tablas crecieron: es
	// cuando más fácil elige mal cómo hacer una consulta.
	for _, tabla := range []string{"productos", "variantes", "precios", "stock"} {
		c.base.Ejecutar(t, `ALTER TABLE `+tabla+` SET (autovacuum_enabled = false)`)
		t.Cleanup(func() {
			_, _ = c.base.Admin.Exec(context.Background(), `ALTER TABLE `+tabla+` RESET (autovacuum_enabled)`)
		})
	}
	var planilla strings.Builder
	planilla.WriteString("producto,categoria,descripcion,atributo1,valor1,atributo2,valor2,sku,codigo_barras,precio,costo,cantidad\n")
	for i := range 5000 {
		fmt.Fprintf(&planilla, "Repuesto número %d,Categoría %d,\"Compatible con Honda, Yamaha y Zanella\",Talle,%d,Color,Negro,SKU-%d,779%010d,\"%d,50\",%d,%d\n",
			i/2, i%2000/40, i%2, i, i, 1000+i, 500+i, i%7)
	}
	inicio := time.Now()
	informe, err := c.importar(t, c.Dueno, contrato.ImportacionPedida{Confirmar: true, Csv: planilla.String()})
	tardo := time.Since(inicio)
	if err != nil || !informe.Confirmada || informe.Filas != 5000 || informe.Productos != 2500 || len(informe.CategoriasNuevas) != 50 {
		t.Fatalf("la importación: %+v, %v", informe, err)
	}
	t.Logf("5.000 filas (%d KB) en %s", planilla.Len()/1024, tardo)
	if tardo > 8*time.Second && !conCarreras {
		t.Errorf("tardó %s", tardo)
	}
	c.RevisarStock(t)

	medir := func(nombre string, fn func() error) {
		t.Helper()
		if err := fn(); err != nil { // la primera vez prepara la consulta
			t.Fatal(err)
		}
		inicio := time.Now()
		if err := fn(); err != nil {
			t.Fatal(err)
		}
		tardo := time.Since(inicio)
		t.Logf("%s: %s", nombre, tardo)
		if tardo > time.Second && !conCarreras {
			t.Errorf("%s tardó %s", nombre, tardo)
		}
	}
	for _, texto := range []string{"", "repuesto 777 negro", "7790000004321", "e"} {
		medir("buscar "+texto, func() error {
			_, err := c.m.BuscarVariantes(c.como(t, c.empleado), contrato.BuscarVariantesRequestObject{
				Params: contrato.BuscarVariantesParams{XNegocioId: c.ID, SucursalId: c.centro, Buscar: &texto},
			})
			return err
		})
		medir("listar "+texto, func() error {
			_, err := c.m.ListarProductos(c.como(t, c.empleado), contrato.ListarProductosRequestObject{
				Params: contrato.ListarProductosParams{XNegocioId: c.ID, SucursalId: c.centro, Buscar: &texto},
			})
			return err
		})
	}

	// 5.000 precios entran justo en una vista previa. Con las dos sucursales son más.
	donde := &c.centro
	simular := func() ([]contrato.PrecioSimulado, error) {
		r, err := c.m.SimularAumento(c.como(t, c.Dueno), contrato.SimularAumentoRequestObject{
			Params: contrato.SimularAumentoParams{XNegocioId: c.ID}, Body: &contrato.AumentoPedido{Porcentaje: numeroDePrueba("10"), SucursalId: donde},
		})
		if err != nil {
			return nil, err
		}
		return r.(contrato.SimularAumento200JSONResponse).Precios, nil
	}
	inicio = time.Now()
	simulados, err := simular()
	t.Logf("simular 5.000 precios: %s", time.Since(inicio))
	if err != nil || len(simulados) != 5000 {
		t.Fatalf("se simularon %d precios, %v", len(simulados), err)
	}
	cambios := make([]contrato.PrecioNuevo, 0, len(simulados))
	for _, p := range simulados {
		cambios = append(cambios, contrato.PrecioNuevo{SucursalId: p.SucursalId, VarianteId: p.VarianteId, Precio: p.Nuevo, Anterior: p.Anterior})
	}
	inicio = time.Now()
	if n, err := c.fijarPrecios(t, c.Dueno, cambios...); err != nil || n != 5000 {
		t.Errorf("se cambiaron %d precios, %v", n, err)
	}
	t.Logf("cambiar 5.000 precios: %s", time.Since(inicio))
	donde = nil
	_, err = simular()
	c.espera(t, err, "demasiados_precios")
}
