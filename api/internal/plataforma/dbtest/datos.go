package dbtest

import (
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

// Lo de este archivo prepara datos sin pasar por la API, para que el test de un
// tema no dependa de que ande otro.

// Negocio es un negocio de prueba con su dueño. Arranca monotributista, en
// prueba y sin sucursales.
type Negocio struct {
	ID      uuid.UUID
	DuenoID uuid.UUID
	Dueno   auth.Identidad

	base *Base
}

// CrearNegocio crea un negocio nuevo, distinto en cada llamada, con un dueño.
func (b *Base) CrearNegocio(t *testing.T) Negocio {
	t.Helper()
	n := Negocio{ID: NuevoID(t), base: b}
	n.DuenoID, n.Dueno = b.CrearUsuario(t)
	b.Ejecutar(t, `INSERT INTO negocios (id, nombre, condicion_iva, prueba_hasta, creado_por)
		VALUES ($1, 'Negocio de prueba', 'monotributo', now() + interval '30 days', $2)`, n.ID, n.DuenoID)
	b.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, creado_por)
		VALUES ($1, $2, $3, 'dueno', $3)`, NuevoID(t), n.ID, n.DuenoID)
	return n
}

// Vencer deja la cuenta en solo lectura desde hace esos días.
func (n Negocio) Vencer(t *testing.T, dias int) {
	t.Helper()
	n.base.Ejecutar(t, `UPDATE negocios SET prueba_hasta = now() - make_interval(days => $2), plan = NULL, plan_vence_en = NULL
		WHERE id = $1`, n.ID, dias)
}

// Contratar le pone un plan pago por 30 días y termina la prueba.
func (n Negocio) Contratar(t *testing.T, plan string, sucursales int) {
	t.Helper()
	n.base.Ejecutar(t, `UPDATE negocios SET prueba_hasta = now(), plan = $2, plan_vence_en = now() + interval '30 days',
		sucursales_contratadas = $3 WHERE id = $1`, n.ID, plan, sucursales)
}

// CrearSucursal abre una sucursal, con el número que sigue.
func (n Negocio) CrearSucursal(t *testing.T, nombre string) uuid.UUID {
	t.Helper()
	id := NuevoID(t)
	n.base.Ejecutar(t, `INSERT INTO sucursales (id, negocio_id, numero, nombre, creado_por)
		SELECT $1, $2, coalesce(max(numero), 0) + 1, $3, $4 FROM sucursales WHERE negocio_id = $2`, id, n.ID, nombre, n.DuenoID)
	n.base.Ejecutar(t, `INSERT INTO contadores (negocio_id, sucursal_id, tipo)
		SELECT $1, $2, unnest(ARRAY['venta', 'devolucion', 'compra'])`, n.ID, id)
	return id
}

// CrearMiembro suma a una persona nueva, "encargado" o "empleado", a una sucursal.
func (n Negocio) CrearMiembro(t *testing.T, rol string, sucursalID uuid.UUID) (uuid.UUID, auth.Identidad) {
	t.Helper()
	id, i := n.base.CrearUsuario(t)
	n.base.Ejecutar(t, `INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por)
		VALUES ($1, $2, $3, $4, $5, $6)`, NuevoID(t), n.ID, id, rol, sucursalID, n.DuenoID)
	return id, i
}

// Producto es un producto de prueba, con una variante por cada valor pedido.
type Producto struct {
	ID          uuid.UUID
	CategoriaID uuid.UUID
	Variantes   []uuid.UUID
}

// CrearProducto crea un producto en una categoría nueva. Con talles, tiene una
// variante por cada uno; sin talles, una sola. Queda sin precio y sin stock.
func (n Negocio) CrearProducto(t *testing.T, nombre string, talles ...string) Producto {
	t.Helper()
	p := Producto{ID: NuevoID(t), CategoriaID: NuevoID(t)}
	n.base.Ejecutar(t, `INSERT INTO categorias (id, negocio_id, nombre, creado_por) VALUES ($1, $2, $3, $4)`,
		p.CategoriaID, n.ID, "Categoría de "+nombre+" "+p.ID.String(), n.DuenoID)
	atributos := []string{}
	if len(talles) > 0 {
		atributos = []string{"Talle"}
	}
	n.base.Ejecutar(t, `INSERT INTO productos (id, negocio_id, categoria_id, nombre, unidad, atributos, creado_por)
		VALUES ($1, $2, $3, $4, 'unidad', $5, $6)`, p.ID, n.ID, p.CategoriaID, nombre, atributos, n.DuenoID)
	agregar := func(valores []string) {
		id := NuevoID(t)
		n.base.Ejecutar(t, `INSERT INTO variantes (id, negocio_id, producto_id, valores, creado_por) VALUES ($1, $2, $3, $4, $5)`,
			id, n.ID, p.ID, valores, n.DuenoID)
		p.Variantes = append(p.Variantes, id)
	}
	for _, talle := range talles {
		agregar([]string{talle})
	}
	if len(talles) == 0 {
		agregar([]string{})
	}
	return p
}

// PonerPrecio fija el precio de lista de una variante en una sucursal.
func (n Negocio) PonerPrecio(t *testing.T, sucursalID, varianteID uuid.UUID, precio string) {
	t.Helper()
	n.base.Ejecutar(t, `INSERT INTO precios (negocio_id, sucursal_id, variante_id, precio) VALUES ($1, $2, $3, $4::text::numeric)
		ON CONFLICT (negocio_id, sucursal_id, variante_id) DO UPDATE SET precio = EXCLUDED.precio`,
		n.ID, sucursalID, varianteID, precio)
}

// CargarStock deja esa cantidad con ese costo promedio, y su movimiento. Es para
// una variante que todavía no tenía stock en la sucursal.
func (n Negocio) CargarStock(t *testing.T, sucursalID, varianteID uuid.UUID, cantidad, costo string) {
	t.Helper()
	n.base.Ejecutar(t, `INSERT INTO stock (negocio_id, sucursal_id, variante_id, cantidad, costo_promedio)
		VALUES ($1, $2, $3, $4::text::numeric, $5::text::numeric)`, n.ID, sucursalID, varianteID, cantidad, costo)
	n.base.Ejecutar(t, `INSERT INTO movimientos_stock (id, negocio_id, sucursal_id, variante_id, tipo, cantidad, costo_unitario, documento_id, creado_por)
		VALUES ($1, $2, $3, $4, 'carga_inicial', $5::text::numeric, $6::text::numeric, $1, $7)`,
		NuevoID(t), n.ID, sucursalID, varianteID, cantidad, costo, n.DuenoID)
}

// Valor devuelve el único valor de una consulta, como texto. Mira todo, sin RLS.
func (b *Base) Valor(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var valor string
	if err := b.Admin.QueryRow(t.Context(), `SELECT coalesce((`+sql+`)::text, '')`, args...).Scan(&valor); err != nil {
		t.Fatalf("consultar: %v", err)
	}
	return valor
}

// Stock devuelve cuánto hay y a qué costo, como "7.000 a 5000.0000".
func (n Negocio) Stock(t *testing.T, sucursalID, varianteID uuid.UUID) string {
	t.Helper()
	return n.base.Valor(t, `SELECT cantidad || ' a ' || costo_promedio FROM stock
		WHERE negocio_id = $1 AND sucursal_id = $2 AND variante_id = $3`, n.ID, sucursalID, varianteID)
}

// RevisarStock comprueba que el saldo de cada variante sea la suma de sus
// movimientos. Todo test que mueva stock tendría que terminar con esto (ADR-0007).
func (n Negocio) RevisarStock(t *testing.T) {
	t.Helper()
	distintos := n.base.Valor(t, `SELECT count(*) FROM (
			SELECT sucursal_id, variante_id, cantidad FROM stock WHERE negocio_id = $1 AND cantidad <> 0
			EXCEPT
			SELECT sucursal_id, variante_id, sum(cantidad)::numeric(12, 3) FROM movimientos_stock WHERE negocio_id = $1 GROUP BY 1, 2
		) d`, n.ID)
	if distintos != "0" {
		t.Errorf("hay %s variantes cuyo stock no es la suma de sus movimientos", distintos)
	}
}
