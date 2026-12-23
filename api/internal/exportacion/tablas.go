package exportacion

import "github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"

// archivo es un .csv del zip.
type archivo struct {
	nombre string // sin el .csv
	que    string // para el LEEME
	sql    string
	args   []any
}

// tabla es una tabla que se exporta tal cual.
type tabla struct {
	nombre   string
	que      string
	columnas string
	orden    string
}

// Las tablas y las columnas van escritas una por una: una columna nueva puede ser
// interna, y no se le tiene que escapar a nadie. Un test compara esta lista con
// la base y falla si alguien suma una y no decide qué hacer con ella.
//
// Nunca salen negocio_id (es siempre el mismo), hash_pedido ni token_hash.
var tablas = []tabla{
	{"sucursales", "Tus sucursales.",
		"id, numero, nombre, archivado_en, creado_por, creado_en", "numero"},
	{"membresias", "Quién trabaja o trabajó en el negocio, con qué rol y en qué sucursal.",
		"id, usuario_id, rol, sucursal_id, baja_en, creado_por, creado_en", "id"},
	{"invitaciones", "Los links que mandaste para sumar gente.",
		"id, rol, sucursal_id, vence_en, usada_en, usada_por, revocada_en, creado_por, creado_en", "id"},
	{"contadores", "El último número de comprobante de cada sucursal.",
		"sucursal_id, tipo, ultimo", "sucursal_id, tipo"},

	{"categorias", "Las categorías de productos.",
		"id, nombre, archivado_en, creado_por, creado_en", "id"},
	{"productos", "Los productos.",
		"id, categoria_id, nombre, unidad, descripcion, atributos, alicuota_iva, archivado_en, creado_por, creado_en", "id"},
	{"variantes", "Cada combinación de un producto, como un talle y un color, con sus códigos.",
		"id, producto_id, valores, sku, codigo_barras, archivado_en, creado_por, creado_en", "id"},
	{"precios", "El precio de lista de cada variante en cada sucursal.",
		"sucursal_id, variante_id, precio", "sucursal_id, variante_id"},
	{"proveedores", "Los proveedores.",
		"id, nombre, archivado_en, creado_por, creado_en", "id"},

	{"stock", "Cuánto hay de cada variante en cada sucursal, y a qué costo promedio.",
		"sucursal_id, variante_id, cantidad, costo_promedio, minimo", "sucursal_id, variante_id"},
	{"movimientos_stock", "Cada entrada y salida de mercadería, en orden. documento_id es la venta, compra o ajuste que la causó.",
		"id, orden, sucursal_id, variante_id, tipo, cantidad, costo_unitario, documento_id, creado_por, creado_en", "orden"},
	{"compras", "Las compras.",
		"id, sucursal_id, numero, proveedor_id, total, anulado_por, anulado_en, motivo_anulacion, creado_por, creado_en", "id"},
	{"compra_lineas", "Qué se compró en cada compra.",
		"id, compra_id, variante_id, cantidad, costo_unitario", "compra_id, id"},
	{"ajustes", "Los ajustes de stock.",
		"id, sucursal_id, variante_id, cantidad, costo_unitario, motivo, detalle, creado_por, creado_en", "id"},
	{"transferencias", "Los envíos de mercadería entre sucursales.",
		"id, origen_id, destino_id, creado_por, creado_en", "id"},
	{"transferencia_lineas", "Qué se mandó en cada transferencia.",
		"id, transferencia_id, variante_id, cantidad, costo_unitario", "transferencia_id, id"},
	{"importaciones", "Las cargas de productos por CSV.",
		"id, sucursal_id, filas, creado_por, creado_en", "id"},

	{"promociones", "Las promociones.",
		"id, sucursal_id, nombre, tipo, porcentaje, lleva, paga, combina_variantes, gratis, medio_pago, desde, hasta, activa, archivado_en, creado_por, creado_en", "id"},
	{"promocion_productos", "A qué productos se aplica cada promoción.",
		"promocion_id, producto_id", "promocion_id, producto_id"},
	{"promocion_categorias", "A qué categorías se aplica cada promoción.",
		"promocion_id, categoria_id", "promocion_id, categoria_id"},
	{"ventas", "Las ventas, con sus totales.",
		"id, sucursal_id, numero, subtotal, descuento_medio_pago, total, promocion_medio_id, anulado_por, anulado_en, motivo_anulacion, creado_por, creado_en", "id"},
	{"venta_lineas", "Qué se vendió en cada venta.",
		"id, venta_id, orden, variante_id, producto_id, categoria_id, descripcion, cantidad, precio_lista, precio_cobrado, promocion_id, importe, descuento_medio_pago, total, alicuota_iva, costo_unitario", "venta_id, orden"},
	{"venta_pagos", "Con qué se pagó cada venta.",
		"venta_id, medio, monto", "venta_id, medio"},
	{"devoluciones", "Las devoluciones.",
		"id, sucursal_id, venta_id, numero, medio_reintegro, total, creado_por, creado_en", "id"},
	{"devolucion_lineas", "Qué se devolvió en cada devolución.",
		"id, devolucion_id, venta_linea_id, cantidad, monto", "devolucion_id, id"},

	{"gasto_categorias", "Las categorías de gastos.",
		"id, nombre, archivado_en, creado_por, creado_en", "id"},
	{"gastos", "Los gastos.",
		"id, sucursal_id, categoria_id, fecha, descripcion, monto, anulado_por, anulado_en, motivo_anulacion, creado_por, creado_en", "id"},
}

// archivos son todos los .csv del zip, en orden. Las consultas se arman pegando
// texto, que en general está mal: acá los nombres salen de la lista de arriba y
// nunca de un pedido. Todas filtran por negocio, además de RLS.
func archivos(a acceso.Actor) []archivo {
	soloNegocio := []any{a.NegocioID}
	lista := []archivo{
		{"ventas_detalle", "Todo lo que vendiste, una fila por producto y con los nombres puestos. Es el que conviene mirar primero.",
			ventasDetalle, []any{a.NegocioID, a.Zona.String()}},
		{"negocio", "Los datos de tu negocio y de tu plan.", negocio, soloNegocio},
		{"usuarios", "Las personas que trabajan o trabajaron en el negocio.", usuarios, soloNegocio},
	}
	for _, t := range tablas {
		lista = append(lista, archivo{t.nombre, t.que,
			"SELECT " + t.columnas + " FROM " + t.nombre + " WHERE negocio_id = $1 ORDER BY " + t.orden, soloNegocio})
	}
	return lista
}

const negocio = `SELECT id, nombre, zona_horaria, condicion_iva, prueba_hasta, plan, plan_vence_en, sucursales_contratadas,
		plan_elegido, sucursales_elegidas, plan_elegido_en, baja_solicitada_en, aviso_borrado_en, creado_por, creado_en
	FROM negocios WHERE id = $1`

// También los que ya no están: lo que registraron sigue a su nombre (CU-04).
const usuarios = `SELECT id, nombre, email FROM usuarios
	WHERE id IN (SELECT usuario_id FROM membresias WHERE negocio_id = $1) ORDER BY id`

// La fecha y la hora van en la zona del negocio ($2), y el comprobante como se
// imprime (acceso.Comprobante).
const ventasDetalle = `SELECT
		to_char(s.numero, 'FM0000') || '-' || to_char(v.numero, 'FM00000000') AS comprobante,
		(v.creado_en AT TIME ZONE $2)::date AS fecha,
		to_char(v.creado_en AT TIME ZONE $2, 'HH24:MI') AS hora,
		s.nombre AS sucursal, u.nombre AS vendedor, l.descripcion AS producto,
		l.cantidad, l.precio_lista, l.precio_cobrado, p.nombre AS promocion, l.importe, l.descuento_medio_pago, l.total,
		l.costo_unitario, round(l.cantidad * l.costo_unitario, 2) AS costo_total,
		v.anulado_en IS NOT NULL AS anulada
	FROM ventas v
	JOIN venta_lineas l     ON l.negocio_id = v.negocio_id AND l.venta_id = v.id
	JOIN sucursales s       ON s.negocio_id = v.negocio_id AND s.id = v.sucursal_id
	LEFT JOIN promociones p ON p.negocio_id = v.negocio_id AND p.id = l.promocion_id
	LEFT JOIN usuarios u    ON u.id = v.creado_por
	WHERE v.negocio_id = $1
	ORDER BY v.creado_en, v.id, l.orden`
