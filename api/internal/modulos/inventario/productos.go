package inventario

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/ids"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/pagina"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errAtributosRepetidos = problema.Nuevo(http.StatusUnprocessableEntity, "atributos_repetidos",
		"dos atributos tienen el mismo nombre: cambiá uno")
	errOtraCantidadDeAtributos = problema.Nuevo(http.StatusUnprocessableEntity, "otra_cantidad_de_atributos",
		"los atributos de un producto se pueden renombrar, pero no agregar ni sacar: tienen que ser tantos como antes")
	errVendidoEnOtraSucursal = problema.Nuevo(http.StatusForbidden, "vendido_en_otra_sucursal",
		"también se vende en otra sucursal: pedile al dueño que le cambie el nombre o lo archive")
	errConStock = problema.Nuevo(http.StatusConflict, "todavia_hay_stock",
		"todavía hay stock: vendelo o ajustalo a cero antes de archivar")
)

// alicuotaGeneral es el IVA de un producto cuando no se indica otro (RN-05).
var alicuotaGeneral = decimal.NewFromInt(21)

// productoNuevo es un producto listo para guardar, con los textos ya limpios.
type productoNuevo struct {
	ID          uuid.UUID
	CategoriaID uuid.UUID
	Nombre      string
	Unidad      string
	Descripcion string
	AlicuotaIVA decimal.Decimal
	Atributos   []string
}

// ListarProductos atiende GET /v1/productos.
func (m *Manejador) ListarProductos(ctx context.Context, req contrato.ListarProductosRequestObject) (contrato.ListarProductosResponseObject, error) {
	p := req.Params
	limite := pagina.Limite(p.Limite)
	despues, err := pagina.Leer(p.Despues)
	if err != nil {
		return nil, err
	}

	var respuesta contrato.ListarProductos200JSONResponse
	err = m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := exigirSucursalVisible(ctx, tx, a, p.SucursalId); err != nil {
			return err
		}
		pedido := sqlcgen.ListarProductosParams{
			NegocioID: a.NegocioID, SucursalID: p.SucursalId, CategoriaID: p.CategoriaId,
			Archivados: siVino(p.Archivados), Patrones: patrones(p.Buscar), Limite: int32(limite) + 1,
		}
		if despues != nil {
			pedido.DespuesNombre, pedido.DespuesID = &despues.Clave, &despues.ID
		}
		filas, err := sqlcgen.New(tx).ListarProductos(ctx, pedido)
		if err != nil {
			return fmt.Errorf("listar los productos: %w", err)
		}
		// La clave es el nombre en minúsculas según la base: Go podría pasarlo a
		// minúsculas de otra forma, y se saltearía alguno.
		filas, respuesta.Siguiente = pagina.Cortar(filas, limite, func(f sqlcgen.ListarProductosRow) pagina.Cursor {
			return pagina.Cursor{Clave: f.NombreMinusculas, ID: f.ID}
		})
		respuesta.Items = make([]contrato.ProductoResumen, 0, len(filas))
		for _, f := range filas {
			resumen := contrato.ProductoResumen{
				Id: f.ID, Nombre: f.Nombre, Categoria: contrato.Referencia{Id: f.CategoriaID, Nombre: f.Categoria},
				Unidad: contrato.Unidad(f.Unidad), Archivado: f.Archivado, Variantes: int(f.Variantes), Stock: f.Stock,
			}
			if f.ConPrecio > 0 {
				resumen.PrecioDesde, resumen.PrecioHasta = &f.PrecioDesde, &f.PrecioHasta
			}
			respuesta.Items = append(respuesta.Items, resumen)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// VerProducto atiende GET /v1/productos/{id}.
func (m *Manejador) VerProducto(ctx context.Context, req contrato.VerProductoRequestObject) (contrato.VerProductoResponseObject, error) {
	var producto contrato.Producto
	err := m.Acceso.Leer(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) (err error) {
		producto, err = leerProducto(ctx, tx, a, req.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.VerProducto200JSONResponse(producto), nil
}

// CrearProducto atiende POST /v1/productos.
func (m *Manejador) CrearProducto(ctx context.Context, req contrato.CrearProductoRequestObject) (contrato.CrearProductoResponseObject, error) {
	var producto contrato.Producto
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		nuevo, variantes, err := leerProductoNuevo(*req.Body)
		if err != nil {
			return err
		}
		// Un producto puede llamarse igual que otro, así que si el pedido se repite
		// nada más lo frena.
		producto, err = leerProducto(ctx, tx, a, nuevo.ID)
		if err == nil && !esElMismo(producto, nuevo, variantes) {
			return acceso.ErrOtroContenido
		}
		if !errors.Is(err, acceso.ErrNoExiste) {
			return err
		}
		if err := ids.Validar(nuevo.ID, a.Ahora); err != nil {
			return err
		}
		if err := exigirCategoria(ctx, tx, a, nuevo.CategoriaID); err != nil {
			return err
		}
		if err := guardarProductos(ctx, tx, a, []productoNuevo{nuevo}); err != nil {
			return err
		}
		if err := crearVariantes(ctx, tx, a, variantes); err != nil {
			return err
		}
		producto, err = leerProducto(ctx, tx, a, nuevo.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CrearProducto201JSONResponse(producto), nil
}

// CambiarProducto atiende PATCH /v1/productos/{id}.
func (m *Manejador) CambiarProducto(ctx context.Context, req contrato.CambiarProductoRequestObject) (contrato.CambiarProductoResponseObject, error) {
	var producto contrato.Producto
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		antes, err := bloquearProducto(ctx, tx, a, req.Id)
		if err != nil {
			return err
		}
		despues, err := conCambios(antes, *req.Body)
		if err != nil {
			return err
		}

		renombra := despues.Nombre != antes.Nombre || !slices.Equal(despues.Atributos, antes.Atributos)
		if renombra || despues.Archivado != antes.Archivado {
			if err := exigirQueNoSeVendaEnOtra(ctx, tx, a, req.Id, nil); err != nil {
				return err
			}
		}
		if despues.CategoriaID != antes.CategoriaID || antes.Archivado && !despues.Archivado {
			if err := exigirCategoria(ctx, tx, a, despues.CategoriaID); err != nil {
				return err
			}
		}
		if despues.Archivado && !antes.Archivado {
			if err := exigirSinStock(ctx, tx, a, req.Id, nil); err != nil {
				return err
			}
		}

		err = sqlcgen.New(tx).CambiarProducto(ctx, sqlcgen.CambiarProductoParams{
			NegocioID: a.NegocioID, ID: req.Id, Nombre: despues.Nombre, CategoriaID: despues.CategoriaID,
			Descripcion: despues.Descripcion, AlicuotaIva: despues.AlicuotaIva, Atributos: despues.Atributos, Archivado: despues.Archivado,
		})
		if err != nil {
			return fmt.Errorf("cambiar el producto: %w", err)
		}
		producto, err = leerProducto(ctx, tx, a, req.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CambiarProducto200JSONResponse(producto), nil
}

// leerProductoNuevo limpia los textos y revisa lo que el contrato no puede
// expresar (RN-04).
func leerProductoNuevo(b contrato.ProductoNuevo) (productoNuevo, []varianteNueva, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return productoNuevo{}, nil, fmt.Errorf("generar el ID: %w", err)
	}
	if b.Id != nil {
		id = *b.Id
	}
	p := productoNuevo{
		ID: id, CategoriaID: b.CategoriaId, Nombre: strings.TrimSpace(b.Nombre), Unidad: string(b.Unidad),
		AlicuotaIVA: alicuotaGeneral, Atributos: limpiarTextos(b.Atributos),
	}
	if b.Descripcion != nil {
		p.Descripcion = strings.TrimSpace(*b.Descripcion)
	}
	if b.AlicuotaIva != nil {
		if p.AlicuotaIVA, err = decimal.NewFromString(string(*b.AlicuotaIva)); err != nil {
			return productoNuevo{}, nil, fmt.Errorf("leer la alícuota: %w", err)
		}
	}
	if hayRepetidos(p.Atributos) {
		return productoNuevo{}, nil, errAtributosRepetidos
	}

	variantes := make([]varianteNueva, 0, len(b.Variantes))
	for _, v := range b.Variantes {
		nueva, err := leerVarianteNueva(p.ID, p.Atributos, v)
		if err != nil {
			return productoNuevo{}, nil, err
		}
		for _, otra := range variantes {
			if mismosValores(otra.Valores, nueva.Valores) {
				if len(p.Atributos) == 0 {
					return productoNuevo{}, nil, errUnaSolaVariante
				}
				return productoNuevo{}, nil, errCombinacionRepetida.ConDetalle(
					"la variante " + strings.Join(nueva.Valores, " · ") + " está dos veces: dejá una sola")
			}
		}
		variantes = append(variantes, nueva)
	}
	return p, variantes, nil
}

// esElMismo dice si el producto que ya está es el que se quiere crear.
func esElMismo(ya contrato.Producto, nuevo productoNuevo, variantes []varianteNueva) bool {
	return ya.Nombre == nuevo.Nombre && ya.Categoria.Id == nuevo.CategoriaID && string(ya.Unidad) == nuevo.Unidad &&
		slices.Equal(ya.Atributos, nuevo.Atributos) && len(ya.Variantes) == len(variantes)
}

// conCambios aplica lo que se pidió cambiar. Lo que no vino queda igual.
func conCambios(p sqlcgen.ProductoParaCambiarRow, b contrato.ProductoCambios) (sqlcgen.ProductoParaCambiarRow, error) {
	if b.Nombre != nil {
		p.Nombre = strings.TrimSpace(*b.Nombre)
	}
	if b.CategoriaId != nil {
		p.CategoriaID = *b.CategoriaId
	}
	if b.Descripcion != nil {
		p.Descripcion = strings.TrimSpace(*b.Descripcion)
	}
	if b.AlicuotaIva != nil {
		alicuota, err := decimal.NewFromString(string(*b.AlicuotaIva))
		if err != nil {
			return p, fmt.Errorf("leer la alícuota: %w", err)
		}
		p.AlicuotaIva = alicuota
	}
	if b.Atributos != nil {
		// Cada variante tiene un valor por atributo: con uno más o uno menos, las
		// que ya existen quedarían rotas.
		if len(*b.Atributos) != len(p.Atributos) {
			return p, errOtraCantidadDeAtributos
		}
		p.Atributos = limpiarTextos(*b.Atributos)
		if hayRepetidos(p.Atributos) {
			return p, errAtributosRepetidos
		}
	}
	if b.Archivado != nil {
		p.Archivado = *b.Archivado
	}
	return p, nil
}

// leerProducto arma un producto como lo ve esa persona: el dueño, en todas las
// sucursales y con costos; los demás, solo en la suya y sin costos.
func leerProducto(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (contrato.Producto, error) {
	q := sqlcgen.New(tx)
	p, err := q.VerProducto(ctx, sqlcgen.VerProductoParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return contrato.Producto{}, acceso.ErrNoExiste
	}
	if err != nil {
		return contrato.Producto{}, fmt.Errorf("leer el producto: %w", err)
	}
	variantes, err := q.VariantesDeProducto(ctx, sqlcgen.VariantesDeProductoParams{NegocioID: a.NegocioID, ProductoID: id})
	if err != nil {
		return contrato.Producto{}, fmt.Errorf("leer las variantes: %w", err)
	}
	filas, err := q.VariantesEnSucursales(ctx, sqlcgen.VariantesEnSucursalesParams{
		NegocioID: a.NegocioID, ProductoID: id, SucursalID: a.SucursalID, // nil en el dueño: todas
	})
	if err != nil {
		return contrato.Producto{}, fmt.Errorf("leer los precios y el stock: %w", err)
	}

	enSucursales := make(map[uuid.UUID][]contrato.VarianteEnSucursal, len(variantes))
	for _, f := range filas {
		s := contrato.VarianteEnSucursal{SucursalId: f.SucursalID, Precio: f.Precio, Stock: f.Stock, Minimo: f.Minimo}
		if a.EsDueno() {
			s.CostoPromedio = &f.CostoPromedio
		}
		enSucursales[f.VarianteID] = append(enSucursales[f.VarianteID], s)
	}
	producto := contrato.Producto{
		Id: p.ID, Nombre: p.Nombre, Categoria: contrato.Referencia{Id: p.CategoriaID, Nombre: p.Categoria},
		Unidad: contrato.Unidad(p.Unidad), Descripcion: p.Descripcion, AlicuotaIva: contrato.AlicuotaIva(p.AlicuotaIva.String()),
		Atributos: p.Atributos, Archivado: p.Archivado, Variantes: make([]contrato.Variante, 0, len(variantes)),
	}
	for _, v := range variantes {
		sucursales := enSucursales[v.ID]
		if sucursales == nil {
			sucursales = []contrato.VarianteEnSucursal{} // para que salga [] y no null
		}
		producto.Variantes = append(producto.Variantes, contrato.Variante{
			Id: v.ID, Valores: v.Valores, Sku: v.Sku, CodigoBarras: v.CodigoBarras, Archivada: v.Archivada, Sucursales: sucursales,
		})
	}
	return producto, nil
}

func guardarProductos(ctx context.Context, tx pgx.Tx, a acceso.Actor, productos []productoNuevo) error {
	p := sqlcgen.CrearProductosParams{NegocioID: a.NegocioID, CreadoPor: a.UsuarioID}
	for _, n := range productos {
		p.Ids = append(p.Ids, n.ID)
		p.Categorias = append(p.Categorias, n.CategoriaID)
		p.Nombres = append(p.Nombres, n.Nombre)
		p.Unidades = append(p.Unidades, n.Unidad)
		p.Descripciones = append(p.Descripciones, n.Descripcion)
		p.Alicuotas = append(p.Alicuotas, n.AlicuotaIVA)
		p.Atributos1 = append(p.Atributos1, elemento(n.Atributos, 0))
		p.Atributos2 = append(p.Atributos2, elemento(n.Atributos, 1))
		p.Atributos3 = append(p.Atributos3, elemento(n.Atributos, 2))
	}
	return conflictoDeCatalogo(sqlcgen.New(tx).CrearProductos(ctx, p), "guardar los productos")
}

// bloquearProducto lee un producto para cambiarlo. Hasta que termine la
// transacción nadie más lo cambia, ni a él ni a sus variantes.
func bloquearProducto(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (sqlcgen.ProductoParaCambiarRow, error) {
	p, err := sqlcgen.New(tx).ProductoParaCambiar(ctx, sqlcgen.ProductoParaCambiarParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return p, acceso.ErrNoExiste
	}
	if err != nil {
		return p, fmt.Errorf("bloquear el producto: %w", err)
	}
	return p, nil
}

func exigirCategoria(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) error {
	archivada, err := sqlcgen.New(tx).CategoriaParaUsar(ctx, sqlcgen.CategoriaParaUsarParams{NegocioID: a.NegocioID, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return acceso.ErrNoExiste
	case err != nil:
		return fmt.Errorf("buscar la categoría: %w", err)
	case archivada:
		return errCategoriaArchivada
	}
	return nil
}

// exigirSucursalVisible controla que un listado se pueda pedir para esa sucursal.
// A diferencia de Actor.Operar, acepta una archivada: es solo para mirar.
func exigirSucursalVisible(ctx context.Context, tx pgx.Tx, a acceso.Actor, sucursalID uuid.UUID) error {
	if err := a.ExigirSucursal(sucursalID); err != nil {
		return err
	}
	existe, err := sqlcgen.New(tx).SucursalDelNegocio(ctx, sqlcgen.SucursalDelNegocioParams{NegocioID: a.NegocioID, ID: sucursalID})
	if err != nil {
		return fmt.Errorf("buscar la sucursal: %w", err)
	}
	if !existe {
		return acceso.ErrNoExiste
	}
	return nil
}

// exigirQueNoSeVendaEnOtra frena al encargado que quiere renombrar o archivar
// algo que tiene precio en otra sucursal: el catálogo es de todas, y esas no son
// suyas. Sin variante, mira el producto entero.
func exigirQueNoSeVendaEnOtra(ctx context.Context, tx pgx.Tx, a acceso.Actor, productoID uuid.UUID, varianteID *uuid.UUID) error {
	if a.EsDueno() {
		return nil
	}
	seVende, err := sqlcgen.New(tx).SeVendeEnOtraSucursal(ctx, sqlcgen.SeVendeEnOtraSucursalParams{
		NegocioID: a.NegocioID, ProductoID: productoID, VarianteID: varianteID, SucursalID: *a.SucursalID,
	})
	if err != nil {
		return fmt.Errorf("buscar precios en otras sucursales: %w", err)
	}
	if seVende {
		return errVendidoEnOtraSucursal
	}
	return nil
}

// exigirSinStock controla que no quede mercadería en ninguna sucursal abierta. Sin
// variante, mira todas las del producto.
//
// La de una archivada no cuenta: puede haber quedado al bajar de plan (RN-29), y no
// habría cómo sacarla. Si la sucursal se vuelve a abrir, el producto se desarchiva.
func exigirSinStock(ctx context.Context, tx pgx.Tx, a acceso.Actor, productoID uuid.UUID, varianteID *uuid.UUID) error {
	cantidades, err := sqlcgen.New(tx).BloquearStockDeProducto(ctx, sqlcgen.BloquearStockDeProductoParams{
		NegocioID: a.NegocioID, ProductoID: productoID, VarianteID: varianteID,
	})
	if err != nil {
		return fmt.Errorf("leer el stock: %w", err)
	}
	if slices.ContainsFunc(cantidades, decimal.Decimal.IsPositive) {
		return errConStock
	}
	return nil
}

// limpiarTextos saca los espacios sobrantes de cada uno. Nunca devuelve nil: la
// base no acepta NULL en una lista.
func limpiarTextos(textos []string) []string {
	limpios := make([]string, 0, len(textos))
	for _, t := range textos {
		limpios = append(limpios, strings.TrimSpace(t))
	}
	return limpios
}

// hayRepetidos no distingue mayúsculas: "Talle" y "talle" son el mismo.
func hayRepetidos(textos []string) bool {
	for i, t := range textos {
		if slices.ContainsFunc(textos[:i], func(otro string) bool { return strings.EqualFold(otro, t) }) {
			return true
		}
	}
	return false
}

// elemento devuelve el que está en esa posición, o "" si la lista es más corta.
func elemento(lista []string, i int) string {
	if i < len(lista) {
		return lista[i]
	}
	return ""
}
