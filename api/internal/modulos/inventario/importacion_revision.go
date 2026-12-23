package inventario

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
)

// importacion es lo que hay que guardar si la planilla no tiene errores.
type importacion struct {
	Filas        int
	CategoriaIDs []uuid.UUID // las nuevas
	Categorias   []string    // sus nombres, en el mismo orden
	Productos    []productoNuevo
	Variantes    []varianteNueva
	Cantidades   []decimal.Decimal // una por variante, igual que los costos
	Costos       []decimal.Decimal
}

// existentes es lo que nombra la planilla y ya está en el negocio.
type existentes struct {
	Productos  map[string]bool
	Categorias map[string]sqlcgen.CategoriasPorNombreRow
	SKUs       map[string]bool
	Codigos    map[string]bool
}

// revision recorre la planilla: anota lo que está mal y va juntando lo que hay
// que guardar.
type revision struct {
	errores    erroresDePlanilla
	guardar    importacion
	existentes existentes
	productos  map[string]*productoEnPlanilla // por nombre en minúsculas
	nuevas     map[string]uuid.UUID           // las categorías que hay que crear, igual
	skus       map[string]int                 // en qué fila apareció cada uno
	codigos    map[string]int
}

// productoEnPlanilla es un producto como lo describe su primera fila. Las demás
// filas con el mismo nombre son sus otras variantes.
type productoEnPlanilla struct {
	productoNuevo
	Categoria string
	Fila      int
	Variantes map[string]int // en qué fila está cada combinación de valores
}

// revisarPlanilla controla todas las filas. La importación solo se puede guardar
// si el informe quedó sin errores.
func revisarPlanilla(ctx context.Context, tx pgx.Tx, a acceso.Actor, texto string) (importacion, contrato.ImportacionInforme, error) {
	r := revision{productos: map[string]*productoEnPlanilla{}, nuevas: map[string]uuid.UUID{}, skus: map[string]int{}, codigos: map[string]int{}}
	filas, err := leerPlanilla(texto, &r.errores)
	if err != nil {
		return importacion{}, contrato.ImportacionInforme{}, err
	}
	if r.existentes, err = buscarExistentes(ctx, tx, a, filas); err != nil {
		return importacion{}, contrato.ImportacionInforme{}, err
	}
	for _, f := range filas {
		if err := r.revisar(f); err != nil {
			return importacion{}, contrato.ImportacionInforme{}, err
		}
	}
	r.guardar.Filas = len(filas)

	informe := contrato.ImportacionInforme{
		Filas: len(filas), Productos: len(r.productos), TotalErrores: r.errores.total,
		// Con algo adelante para que nunca sean nil: tienen que salir [] y no null.
		CategoriasNuevas: append([]string{}, r.guardar.Categorias...),
		Errores:          append([]contrato.ErrorDeFila{}, r.errores.lista...),
	}
	slices.SortFunc(informe.CategoriasNuevas, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	// Los errores de lectura se anotaron antes que los demás.
	slices.SortStableFunc(informe.Errores, func(x, y contrato.ErrorDeFila) int { return x.Fila - y.Fila })
	return r.guardar, informe, nil
}

// buscarExistentes hace tres consultas para toda la planilla, y no tres por fila.
func buscarExistentes(ctx context.Context, tx pgx.Tx, a acceso.Actor, filas []filaDePlanilla) (existentes, error) {
	ya := existentes{
		Productos: map[string]bool{}, Categorias: map[string]sqlcgen.CategoriasPorNombreRow{},
		SKUs: map[string]bool{}, Codigos: map[string]bool{},
	}
	columna := func(titulo string) []string {
		celdas := make([]string, 0, len(filas))
		for _, f := range filas {
			celdas = append(celdas, f.celda(titulo))
		}
		return celdas
	}
	q := sqlcgen.New(tx)
	productos, err := q.ProductosQueYaExisten(ctx, sqlcgen.ProductosQueYaExistenParams{NegocioID: a.NegocioID, Nombres: columna("producto")})
	if err != nil {
		return ya, fmt.Errorf("buscar los productos: %w", err)
	}
	for _, nombre := range productos {
		ya.Productos[nombre] = true
	}
	categorias, err := q.CategoriasPorNombre(ctx, sqlcgen.CategoriasPorNombreParams{NegocioID: a.NegocioID, Nombres: columna("categoria")})
	if err != nil {
		return ya, fmt.Errorf("buscar las categorías: %w", err)
	}
	for _, c := range categorias {
		ya.Categorias[c.Nombre] = c
	}
	codigos, err := q.CodigosEnUso(ctx, sqlcgen.CodigosEnUsoParams{NegocioID: a.NegocioID, Skus: columna("sku"), Codigos: columna("codigo_barras")})
	if err != nil {
		return ya, fmt.Errorf("buscar los códigos: %w", err)
	}
	for _, c := range codigos {
		if c.Columna == "sku" {
			ya.SKUs[c.Codigo] = true
		} else {
			ya.Codigos[c.Codigo] = true
		}
	}
	return ya, nil
}

// revisar controla una fila y la suma a lo que hay que guardar.
func (r *revision) revisar(f filaDePlanilla) error {
	atributos, valores := r.atributos(f)
	producto, err := r.producto(f, atributos, valores)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generar el ID: %w", err)
	}
	r.guardar.Variantes = append(r.guardar.Variantes, varianteNueva{
		ID: id, ProductoID: producto.ID, Valores: valores,
		SKU:          r.codigo(f, "sku", r.existentes.SKUs, r.skus),
		CodigoBarras: r.codigo(f, "codigo_barras", r.existentes.Codigos, r.codigos),
		Precio:       r.numero(f, "precio", "falta el precio", 12, 2),
	})
	// Los largos son los de las columnas en la base.
	r.guardar.Costos = append(r.guardar.Costos, r.numero(f, "costo", "falta el costo: sin él no se puede saber cuánto ganás", 10, 4))
	cantidad := r.numero(f, "cantidad", "falta la cantidad: si no tenés stock, poné 0", 9, 3)
	if producto.Unidad == "unidad" && !cantidad.IsInteger() {
		r.errores.anotar(f.Numero, "cantidad", "se vende por unidad: tiene que ser un número entero")
	}
	r.guardar.Cantidades = append(r.guardar.Cantidades, cantidad)
	return nil
}

// producto busca el de esta fila o, si es la primera que lo nombra, lo suma.
func (r *revision) producto(f filaDePlanilla, atributos, valores []string) (*productoEnPlanilla, error) {
	nombre := r.texto(f, "producto", "falta el nombre del producto", 120)
	categoria := r.texto(f, "categoria", "falta la categoría", 120)
	p := &productoEnPlanilla{
		productoNuevo: productoNuevo{
			Nombre: nombre, Unidad: strings.ToLower(f.celda("unidad")), Descripcion: r.texto(f, "descripcion", "", 2000),
			AlicuotaIVA: alicuotaGeneral, Atributos: atributos,
		},
		Categoria: categoria, Fila: f.Numero, Variantes: map[string]int{},
	}
	if p.Unidad == "" {
		p.Unidad = "unidad"
	}
	if !slices.Contains([]string{"unidad", "kg", "litro", "metro"}, p.Unidad) {
		r.errores.anotar(f.Numero, "unidad", "tiene que ser unidad, kg, litro o metro")
	}
	if nombre == "" {
		return p, nil
	}
	if r.existentes.Productos[nombre] {
		r.errores.anotar(f.Numero, "producto", "ya tenés un producto con este nombre: la planilla solo crea productos nuevos")
	}

	combinacion := strings.ToLower(strings.Join(valores, "\n"))
	if primera, hay := r.productos[strings.ToLower(nombre)]; hay {
		r.comparar(f, primera, p)
		if fila, repetida := primera.Variantes[combinacion]; repetida {
			r.errores.anotar(f.Numero, "producto", fmt.Sprintf(
				"es igual a la fila %d: para cargar varias variantes, cada una lleva un valor distinto en valor1, valor2 o valor3", fila))
		} else {
			primera.Variantes[combinacion] = f.Numero
		}
		return primera, nil
	}

	var err error
	if p.ID, err = uuid.NewV7(); err != nil {
		return nil, fmt.Errorf("generar el ID: %w", err)
	}
	if p.CategoriaID, err = r.categoria(f, categoria); err != nil {
		return nil, err
	}
	p.Variantes[combinacion] = f.Numero
	r.productos[strings.ToLower(nombre)] = p
	r.guardar.Productos = append(r.guardar.Productos, p.productoNuevo)
	return p, nil
}

// comparar controla que otra fila del mismo producto lo describa igual: si no,
// habría que adivinar cuál de las dos vale.
func (r *revision) comparar(f filaDePlanilla, primera, esta *productoEnPlanilla) {
	igual := fmt.Sprintf("tiene que ser igual a la de la fila %d, que es el mismo producto", primera.Fila)
	if !strings.EqualFold(primera.Categoria, esta.Categoria) {
		r.errores.anotar(f.Numero, "categoria", igual)
	}
	if primera.Unidad != esta.Unidad {
		r.errores.anotar(f.Numero, "unidad", igual)
	}
	if primera.Descripcion != esta.Descripcion {
		r.errores.anotar(f.Numero, "descripcion", igual)
	}
	if !slices.EqualFunc(primera.Atributos, esta.Atributos, strings.EqualFold) {
		r.errores.anotar(f.Numero, "atributo1", fmt.Sprintf(
			"los atributos tienen que ser los mismos, y en el mismo orden, que en la fila %d, que es el mismo producto", primera.Fila))
	}
}

// categoria devuelve la que tiene ese nombre, o la suma a las que hay que crear.
func (r *revision) categoria(f filaDePlanilla, nombre string) (uuid.UUID, error) {
	if nombre == "" {
		return uuid.Nil, nil // ya se anotó que falta
	}
	if c, hay := r.existentes.Categorias[nombre]; hay {
		if c.Archivada {
			r.errores.anotar(f.Numero, "categoria", "esa categoría está archivada: elegí otra o sacala del archivo")
		}
		return c.ID, nil
	}
	if id, hay := r.nuevas[strings.ToLower(nombre)]; hay {
		return id, nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return id, fmt.Errorf("generar el ID: %w", err)
	}
	r.nuevas[strings.ToLower(nombre)] = id
	r.guardar.CategoriaIDs = append(r.guardar.CategoriaIDs, id)
	r.guardar.Categorias = append(r.guardar.Categorias, nombre)
	return id, nil
}

// atributos lee los pares atributo y valor. Devuelve listas vacías si el producto
// no tiene variantes.
func (r *revision) atributos(f filaDePlanilla) (atributos, valores []string) {
	atributos, valores = []string{}, []string{}
	for _, n := range []string{"1", "2", "3"} {
		atributo, valor := r.texto(f, "atributo"+n, "", 40), r.texto(f, "valor"+n, "", 60)
		if atributo == "" && valor == "" {
			continue
		}
		if valor == "" {
			r.errores.anotar(f.Numero, "valor"+n, "falta el valor de "+atributo)
		}
		if atributo == "" {
			r.errores.anotar(f.Numero, "atributo"+n, "falta decir qué es "+valor+", por ejemplo Talle o Color")
		}
		atributos, valores = append(atributos, atributo), append(valores, valor)
	}
	if hayRepetidos(atributos) {
		r.errores.anotar(f.Numero, "atributo1", "dos atributos tienen el mismo nombre: cambiá uno")
	}
	return atributos, valores
}

// texto lee una celda. Si está vacía anota siFalta, salvo que sea opcional.
func (r *revision) texto(f filaDePlanilla, columna, siFalta string, maximo int) string {
	t := f.celda(columna)
	if t == "" && siFalta != "" {
		r.errores.anotar(f.Numero, columna, siFalta)
	}
	if utf8.RuneCountInString(t) > maximo {
		r.errores.anotar(f.Numero, columna, fmt.Sprintf("es demasiado largo: puede tener hasta %d letras", maximo))
	}
	return t
}

// numero lee una celda que tiene que tener un número.
func (r *revision) numero(f filaDePlanilla, columna, siFalta string, enteros, decimales int32) decimal.Decimal {
	t := f.celda(columna)
	if t == "" {
		r.errores.anotar(f.Numero, columna, siFalta)
		return decimal.Zero
	}
	n, mal := leerNumero(t, enteros, decimales)
	if mal != "" {
		r.errores.anotar(f.Numero, columna, mal)
		return decimal.Zero
	}
	return n
}

// codigo lee un SKU o un código de barras, que no se repiten en el negocio
// (RN-06). vistos dice en qué fila apareció cada uno.
func (r *revision) codigo(f filaDePlanilla, columna string, usados map[string]bool, vistos map[string]int) string {
	c := r.texto(f, columna, "", 60)
	if c == "" {
		return c
	}
	if codigoRoto.MatchString(c) {
		r.errores.anotar(f.Numero, columna, "Excel lo acortó y se perdieron cifras: dale formato de texto a la columna y volvé a escribirlo")
	}
	if usados[c] {
		r.errores.anotar(f.Numero, columna, "ya lo tiene otra variante del negocio: usá otro")
	}
	if fila, repetido := vistos[c]; repetido {
		r.errores.anotar(f.Numero, columna, fmt.Sprintf("es el mismo que en la fila %d: usá otro", fila))
	} else {
		vistos[c] = f.Numero
	}
	return c
}
