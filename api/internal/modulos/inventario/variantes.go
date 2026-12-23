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
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/planes"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	errOtraCantidadDeValores = problema.Nuevo(http.StatusUnprocessableEntity, "otra_cantidad_de_valores",
		"cada variante lleva un valor por cada atributo del producto")
	errUnaSolaVariante = problema.Nuevo(http.StatusUnprocessableEntity, "una_sola_variante",
		"un producto sin atributos tiene una sola variante: para tener más, crealo con un atributo, como Talle")
	errCombinacionRepetida = problema.Nuevo(http.StatusUnprocessableEntity, "combinacion_repetida", "esa variante está dos veces")
	errVarianteExistente   = problema.Nuevo(http.StatusConflict, "variante_existente",
		"este producto ya tiene esa variante: si está archivada, sacala del archivo")
	errProductoArchivado = problema.Nuevo(http.StatusConflict, "producto_archivado",
		"el producto está archivado: sacalo del archivo para agregarle variantes")
	errUltimaVariante = problema.Nuevo(http.StatusConflict, "ultima_variante",
		"es la única variante activa: si ya no lo vendés, archivá el producto")
	errSKURepetido    = problema.Nuevo(http.StatusConflict, "sku_repetido", "ese SKU ya lo tiene otra variante: usá otro")
	errCodigoRepetido = problema.Nuevo(http.StatusConflict, "codigo_barras_repetido",
		"ese código de barras ya lo tiene otra variante: usá otro")
)

const (
	// diasDeMasVendidos es cuánto se mira para atrás al ofrecer lo más vendido.
	diasDeMasVendidos = 90
	// limiteDeBusqueda es cuántas variantes se ofrecen si no se pide otra cantidad.
	limiteDeBusqueda = 12
)

// varianteNueva es una variante lista para guardar, con los textos ya limpios.
type varianteNueva struct {
	ID           uuid.UUID
	ProductoID   uuid.UUID
	Valores      []string
	SKU          string // vacío: sin código
	CodigoBarras string
	Precio       decimal.Decimal
}

// AgregarVariante atiende POST /v1/productos/{id}/variantes.
func (m *Manejador) AgregarVariante(ctx context.Context, req contrato.AgregarVarianteRequestObject) (contrato.AgregarVarianteResponseObject, error) {
	var producto contrato.Producto
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		p, err := bloquearProducto(ctx, tx, a, req.Id)
		if err != nil {
			return err
		}
		if p.Archivado {
			return errProductoArchivado
		}
		if len(p.Atributos) == 0 {
			return errUnaSolaVariante
		}
		nueva, err := leerVarianteNueva(req.Id, p.Atributos, *req.Body)
		if err != nil {
			return err
		}
		if err := exigirCombinacionLibre(ctx, tx, a, req.Id, nueva.ID, nueva.Valores); err != nil {
			return err
		}
		if err := crearVariantes(ctx, tx, a, []varianteNueva{nueva}); err != nil {
			return err
		}
		producto, err = leerProducto(ctx, tx, a, req.Id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.AgregarVariante201JSONResponse(producto), nil
}

// CambiarVariante atiende PATCH /v1/variantes/{id}.
func (m *Manejador) CambiarVariante(ctx context.Context, req contrato.CambiarVarianteRequestObject) (contrato.CambiarVarianteResponseObject, error) {
	var producto contrato.Producto
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		productoID, err := productoDeVariante(ctx, tx, a, req.Id)
		if err != nil {
			return err
		}
		p, err := bloquearProducto(ctx, tx, a, productoID)
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)
		variantes, err := q.VariantesDeProducto(ctx, sqlcgen.VariantesDeProductoParams{NegocioID: a.NegocioID, ProductoID: productoID})
		if err != nil {
			return fmt.Errorf("leer las variantes: %w", err)
		}
		antes := variantes[slices.IndexFunc(variantes, func(v sqlcgen.VariantesDeProductoRow) bool { return v.ID == req.Id })]

		despues := antes
		if req.Body.Valores != nil {
			despues.Valores = limpiarTextos(*req.Body.Valores)
			if len(despues.Valores) != len(p.Atributos) {
				return errOtraCantidadDeValores
			}
		}
		if req.Body.Sku != nil {
			despues.Sku = codigoONada(*req.Body.Sku)
		}
		if req.Body.CodigoBarras != nil {
			despues.CodigoBarras = codigoONada(*req.Body.CodigoBarras)
		}
		if req.Body.Archivada != nil {
			despues.Archivada = *req.Body.Archivada
		}

		renombra := !slices.Equal(despues.Valores, antes.Valores)
		if renombra || despues.Archivada != antes.Archivada {
			if err := exigirQueNoSeVendaEnOtra(ctx, tx, a, productoID, &req.Id); err != nil {
				return err
			}
		}
		if renombra {
			if err := exigirCombinacionLibre(ctx, tx, a, productoID, req.Id, despues.Valores); err != nil {
				return err
			}
		}
		if despues.Archivada && !antes.Archivada {
			quedaOtra := slices.ContainsFunc(variantes, func(v sqlcgen.VariantesDeProductoRow) bool { return v.ID != req.Id && !v.Archivada })
			if !quedaOtra {
				return errUltimaVariante
			}
			if err := exigirSinStock(ctx, tx, a, productoID, &req.Id); err != nil {
				return err
			}
		}
		if err := exigirCodigosLibres(ctx, tx, a, soloSiCambio(antes.Sku, despues.Sku), soloSiCambio(antes.CodigoBarras, despues.CodigoBarras)); err != nil {
			return err
		}

		err = q.CambiarVariante(ctx, sqlcgen.CambiarVarianteParams{
			NegocioID: a.NegocioID, ID: req.Id, Valores: despues.Valores,
			Sku: despues.Sku, CodigoBarras: despues.CodigoBarras, Archivada: despues.Archivada,
		})
		if err != nil {
			return conflictoDeCatalogo(err, "cambiar la variante")
		}
		producto, err = leerProducto(ctx, tx, a, productoID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.CambiarVariante200JSONResponse(producto), nil
}

// FijarMinimo atiende PUT /v1/variantes/{id}/minimo.
func (m *Manejador) FijarMinimo(ctx context.Context, req contrato.FijarMinimoRequestObject) (contrato.FijarMinimoResponseObject, error) {
	var producto contrato.Producto
	err := m.Acceso.Escribir(ctx, req.Params.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := a.ExigirRol(acceso.Encargado, acceso.Dueno); err != nil {
			return err
		}
		if err := a.ExigirFuncion(planes.AlertasStock); err != nil {
			return err
		}
		if err := a.Operar(ctx, tx, req.Body.SucursalId); err != nil {
			return err
		}
		productoID, err := productoDeVariante(ctx, tx, a, req.Id)
		if err != nil {
			return err
		}
		err = sqlcgen.New(tx).FijarMinimo(ctx, sqlcgen.FijarMinimoParams{
			NegocioID: a.NegocioID, SucursalID: req.Body.SucursalId, VarianteID: req.Id, Minimo: req.Body.Minimo,
		})
		if err != nil {
			return fmt.Errorf("fijar el mínimo: %w", err)
		}
		producto, err = leerProducto(ctx, tx, a, productoID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return contrato.FijarMinimo200JSONResponse(producto), nil
}

// BuscarVariantes atiende GET /v1/variantes.
func (m *Manejador) BuscarVariantes(ctx context.Context, req contrato.BuscarVariantesRequestObject) (contrato.BuscarVariantesResponseObject, error) {
	p := req.Params
	limite := limiteDeBusqueda
	if p.Limite != nil {
		limite = *p.Limite
	}
	texto := ""
	if p.Buscar != nil {
		texto = strings.TrimSpace(*p.Buscar)
	}

	var respuesta contrato.BuscarVariantes200JSONResponse
	err := m.Acceso.Leer(ctx, p.XNegocioId, func(tx pgx.Tx, a acceso.Actor) error {
		if err := exigirSucursalVisible(ctx, tx, a, p.SucursalId); err != nil {
			return err
		}
		filas, err := sqlcgen.New(tx).BuscarParaVender(ctx, sqlcgen.BuscarParaVenderParams{
			NegocioID: a.NegocioID, SucursalID: p.SucursalId, Texto: texto, Patrones: patrones(p.Buscar),
			VendidasDesde: a.Ahora.AddDate(0, 0, -diasDeMasVendidos), Limite: int32(limite),
		})
		if err != nil {
			return fmt.Errorf("buscar variantes: %w", err)
		}
		respuesta = make(contrato.BuscarVariantes200JSONResponse, 0, len(filas))
		for _, f := range filas {
			valores := make([]contrato.ValorDeAtributo, 0, len(f.Valores))
			for i, valor := range f.Valores {
				valores = append(valores, contrato.ValorDeAtributo{Atributo: elemento(f.Atributos, i), Valor: valor})
			}
			variante := contrato.VarianteVenta{
				Id: f.ID, ProductoId: f.ProductoID, Producto: f.Nombre, Valores: valores, CategoriaId: f.CategoriaID, Categoria: f.Categoria,
				Unidad: contrato.Unidad(f.Unidad), Sku: f.Sku, CodigoBarras: f.CodigoBarras, Stock: f.Stock,
			}
			if f.TienePrecio {
				variante.Precio = &f.Precio
			}
			respuesta = append(respuesta, variante)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return respuesta, nil
}

// leerVarianteNueva limpia los textos y controla que tenga un valor por atributo.
func leerVarianteNueva(productoID uuid.UUID, atributos []string, v contrato.VarianteNueva) (varianteNueva, error) {
	if len(v.Valores) != len(atributos) {
		return varianteNueva{}, errOtraCantidadDeValores
	}
	id, err := uuid.NewV7()
	if err != nil {
		return varianteNueva{}, fmt.Errorf("generar el ID: %w", err)
	}
	nueva := varianteNueva{ID: id, ProductoID: productoID, Valores: limpiarTextos(v.Valores), Precio: v.Precio}
	if v.Sku != nil {
		nueva.SKU = strings.TrimSpace(*v.Sku)
	}
	if v.CodigoBarras != nil {
		nueva.CodigoBarras = strings.TrimSpace(*v.CodigoBarras)
	}
	return nueva, nil
}

// crearVariantes guarda variantes con su primer precio: el dueño lo fija en todas
// las sucursales, y el encargado solo en la suya (RN-12).
func crearVariantes(ctx context.Context, tx pgx.Tx, a acceso.Actor, variantes []varianteNueva) error {
	var skus, codigos []string
	for _, v := range variantes {
		skus = append(skus, v.SKU)
		codigos = append(codigos, v.CodigoBarras)
	}
	if err := exigirCodigosLibres(ctx, tx, a, skus, codigos); err != nil {
		return err
	}
	if err := guardarVariantes(ctx, tx, a, variantes); err != nil {
		return err
	}

	var sucursales []uuid.UUID
	if a.EsDueno() {
		var err error
		if sucursales, err = sqlcgen.New(tx).SucursalesActivas(ctx, a.NegocioID); err != nil {
			return fmt.Errorf("listar las sucursales: %w", err)
		}
	} else {
		if err := a.Operar(ctx, tx, *a.SucursalID); err != nil {
			return err
		}
		sucursales = []uuid.UUID{*a.SucursalID}
	}
	var precios []contrato.PrecioNuevo
	for _, s := range sucursales {
		for _, v := range variantes {
			precios = append(precios, contrato.PrecioNuevo{SucursalId: s, VarianteId: v.ID, Precio: v.Precio})
		}
	}
	_, err := guardarPrecios(ctx, tx, a, precios)
	return err
}

func guardarVariantes(ctx context.Context, tx pgx.Tx, a acceso.Actor, variantes []varianteNueva) error {
	p := sqlcgen.CrearVariantesParams{NegocioID: a.NegocioID, CreadoPor: a.UsuarioID}
	for _, v := range variantes {
		p.Ids = append(p.Ids, v.ID)
		p.Productos = append(p.Productos, v.ProductoID)
		p.Valores1 = append(p.Valores1, elemento(v.Valores, 0))
		p.Valores2 = append(p.Valores2, elemento(v.Valores, 1))
		p.Valores3 = append(p.Valores3, elemento(v.Valores, 2))
		p.Skus = append(p.Skus, v.SKU)
		p.Codigos = append(p.Codigos, v.CodigoBarras)
	}
	return conflictoDeCatalogo(sqlcgen.New(tx).CrearVariantes(ctx, p), "guardar las variantes")
}

func productoDeVariante(ctx context.Context, tx pgx.Tx, a acceso.Actor, id uuid.UUID) (uuid.UUID, error) {
	productoID, err := sqlcgen.New(tx).ProductoDeVariante(ctx, sqlcgen.ProductoDeVarianteParams{NegocioID: a.NegocioID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, acceso.ErrNoExiste
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("buscar la variante: %w", err)
	}
	return productoID, nil
}

// exigirCombinacionLibre controla que ninguna otra variante del producto tenga
// esos valores. Quien la llama ya bloqueó el producto.
func exigirCombinacionLibre(ctx context.Context, tx pgx.Tx, a acceso.Actor, productoID, varianteID uuid.UUID, valores []string) error {
	variantes, err := sqlcgen.New(tx).VariantesDeProducto(ctx, sqlcgen.VariantesDeProductoParams{NegocioID: a.NegocioID, ProductoID: productoID})
	if err != nil {
		return fmt.Errorf("leer las variantes: %w", err)
	}
	for _, v := range variantes {
		if v.ID != varianteID && mismosValores(v.Valores, valores) {
			return errVarianteExistente
		}
	}
	return nil
}

// exigirCodigosLibres controla que ninguno se repita, ni entre ellos ni con los
// que ya hay en el negocio (RN-06). Los vacíos no cuentan.
//
// La base también lo controla, pero no dice cuál es el repetido.
func exigirCodigosLibres(ctx context.Context, tx pgx.Tx, a acceso.Actor, skus, codigos []string) error {
	skus, codigos = sinVacios(skus), sinVacios(codigos)
	if len(skus)+len(codigos) == 0 {
		return nil
	}
	if repetido := primerRepetido(skus); repetido != "" {
		return errSKURepetido.ConDetalle("el SKU " + repetido + " está en dos variantes: cambiá uno")
	}
	if repetido := primerRepetido(codigos); repetido != "" {
		return errCodigoRepetido.ConDetalle("el código de barras " + repetido + " está en dos variantes: cambiá uno")
	}
	enUso, err := sqlcgen.New(tx).CodigosEnUso(ctx, sqlcgen.CodigosEnUsoParams{NegocioID: a.NegocioID, Skus: skus, Codigos: codigos})
	if err != nil {
		return fmt.Errorf("buscar los códigos: %w", err)
	}
	if len(enUso) == 0 {
		return nil
	}
	if enUso[0].Columna == "sku" {
		return errSKURepetido.ConDetalle("el SKU " + enUso[0].Codigo + " ya lo tiene otra variante: usá otro")
	}
	return errCodigoRepetido.ConDetalle("el código de barras " + enUso[0].Codigo + " ya lo tiene otra variante: usá otro")
}

// mismosValores no distingue mayúsculas: un talle "m" es el talle "M".
func mismosValores(a, b []string) bool { return slices.EqualFunc(a, b, strings.EqualFold) }

// codigoONada limpia un SKU o código de barras. Vacío es sin código: en la base
// va NULL, porque dos variantes sin código no se repiten.
func codigoONada(texto string) *string {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return nil
	}
	return &texto
}

// soloSiCambio devuelve el código nuevo para revisarlo, o ninguno si es el mismo
// que ya tenía.
func soloSiCambio(antes, despues *string) []string {
	if despues == nil || antes != nil && *antes == *despues {
		return nil
	}
	return []string{*despues}
}

func sinVacios(textos []string) []string {
	return slices.DeleteFunc(slices.Clone(textos), func(t string) bool { return t == "" })
}

// primerRepetido devuelve el primero que ya había aparecido, o "" si no hay.
func primerRepetido(textos []string) string {
	vistos := make(map[string]bool, len(textos))
	for _, t := range textos {
		if vistos[t] {
			return t
		}
		vistos[t] = true
	}
	return ""
}

// patrones arma un LIKE por cada palabra que se busca. % y _ son comodines en un
// LIKE: se escapan para buscarlos tal cual. Nunca devuelve nil.
func patrones(buscar *string) []string {
	lista := []string{}
	if buscar == nil {
		return lista
	}
	comodines := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	for _, palabra := range strings.Fields(*buscar) {
		lista = append(lista, "%"+comodines.Replace(palabra)+"%")
	}
	return lista
}
