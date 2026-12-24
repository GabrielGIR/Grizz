-- Categorías de gasto.

-- name: ListarGastoCategorias :many
SELECT id, nombre, (archivado_en IS NOT NULL)::bool AS archivada
FROM gasto_categorias
WHERE negocio_id = $1 AND (archivado_en IS NULL OR sqlc.arg(archivadas)::bool)
ORDER BY lower(nombre), id;

-- name: CrearGastoCategoria :exec
INSERT INTO gasto_categorias (id, negocio_id, nombre, creado_por) VALUES ($1, $2, $3, $4);

-- name: CambiarGastoCategoria :one
-- Lo que llega vacío queda como estaba.
UPDATE gasto_categorias
SET nombre = coalesce(sqlc.narg(nombre), nombre),
    archivado_en = CASE WHEN coalesce(sqlc.narg(archivada)::bool, archivado_en IS NOT NULL)
      THEN coalesce(archivado_en, now()) END
WHERE negocio_id = sqlc.arg(negocio_id) AND id = sqlc.arg(id)
RETURNING id, nombre, (archivado_en IS NOT NULL)::bool AS archivada;

-- name: GastoCategoriaArchivada :one
-- FOR SHARE: mientras se registra el gasto, nadie la puede archivar.
SELECT (archivado_en IS NOT NULL)::bool AS archivada
FROM gasto_categorias WHERE negocio_id = $1 AND id = $2 FOR SHARE;

-- Gastos.

-- name: HashDelGasto :one
SELECT hash_pedido FROM gastos WHERE negocio_id = $1 AND id = $2;

-- name: CrearGasto :execrows
INSERT INTO gastos (id, negocio_id, sucursal_id, categoria_id, fecha, descripcion, monto, hash_pedido, creado_por)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (id) DO NOTHING;

-- name: VerGasto :one
SELECT g.id, g.fecha, g.categoria_id, c.nombre AS categoria, g.monto, g.descripcion, g.sucursal_id,
  u.nombre AS usuario, g.anulado_en, g.motivo_anulacion
FROM gastos g
JOIN gasto_categorias c ON c.negocio_id = g.negocio_id AND c.id = g.categoria_id
JOIN usuarios u ON u.id = g.creado_por
WHERE g.negocio_id = $1 AND g.id = $2;

-- name: ListarGastos :many
-- Los últimos primero, también los anulados.
SELECT g.id, g.fecha, g.categoria_id, c.nombre AS categoria, g.monto, g.descripcion, g.sucursal_id,
  u.nombre AS usuario, g.anulado_en, g.motivo_anulacion
FROM gastos g
JOIN gasto_categorias c ON c.negocio_id = g.negocio_id AND c.id = g.categoria_id
JOIN usuarios u ON u.id = g.creado_por
WHERE g.negocio_id = sqlc.arg(negocio_id) AND g.fecha >= sqlc.arg(desde) AND g.fecha < sqlc.arg(hasta)
ORDER BY g.fecha DESC, g.id DESC;

-- name: AnularGasto :exec
-- Si ya estaba anulado no cambia nada: queda quién y por qué lo hizo primero.
UPDATE gastos
SET anulado_por = sqlc.arg(usuario_id)::uuid, anulado_en = now(), motivo_anulacion = sqlc.arg(motivo)::text
WHERE negocio_id = sqlc.arg(negocio_id) AND id = sqlc.arg(id) AND anulado_en IS NULL;

-- Dashboard. Las tres consultas de montos reciben una tasa por día y multiplican
-- por ella: así la misma cuenta sirve para pesos, para pesos reales y para
-- dólares. Un día sin tasa no suma y queda avisado en sin_tasa.

-- name: PrimerMes :one
-- LEAST ignora el gasto si no hay ninguno.
SELECT date_trunc('month', LEAST(
    (n.creado_en AT TIME ZONE sqlc.arg(zona)::text)::date,
    (SELECT min(g.fecha) FROM gastos g WHERE g.negocio_id = n.id AND g.anulado_en IS NULL)
  ))::date AS primer_mes
FROM negocios n WHERE n.id = sqlc.arg(negocio_id);

-- name: IndicesDePrecios :many
-- Los del período y el último publicado, que es la base (RN-21).
SELECT i.mes, i.indice FROM ipc_mensual i
WHERE i.mes >= sqlc.arg(desde) OR i.mes = (SELECT max(u.mes) FROM ipc_mensual u)
ORDER BY i.mes;

-- name: Cotizaciones :many
-- Las del período y la última anterior, que vale hasta que haya otra (RN-22).
SELECT c.fecha, c.venta FROM cotizaciones_dolar c
WHERE c.tipo = sqlc.arg(tipo) AND c.fecha < sqlc.arg(hasta)::date AND c.fecha >= coalesce(
  (SELECT max(p.fecha) FROM cotizaciones_dolar p WHERE p.tipo = sqlc.arg(tipo) AND p.fecha <= sqlc.arg(desde)::date),
  sqlc.arg(desde)::date)
ORDER BY c.fecha;

-- name: SumarLineas :many
-- Lo vendido y lo devuelto por mes y producto, sin IVA (RN-32). La línea de venta
-- guarda alícuota 0 si el negocio era monotributista. La categoría es la que
-- tenía el producto al venderse.
WITH tasas AS (
  SELECT unnest(sqlc.arg(dias)::date[]) AS dia, unnest(sqlc.arg(tasas)::numeric[]) AS tasa
), lineas AS (
  SELECT (v.creado_en AT TIME ZONE sqlc.arg(zona)::text)::date AS dia, l.producto_id, l.categoria_id,
    round(l.total / (1 + l.alicuota_iva / 100), 2) AS vendido, 0 AS devuelto, l.cantidad * l.costo_unitario AS costo
  FROM ventas v
  JOIN venta_lineas l ON l.negocio_id = v.negocio_id AND l.venta_id = v.id
  WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.anulado_en IS NULL
    AND v.creado_en >= sqlc.arg(desde)::timestamptz AND v.creado_en < sqlc.arg(hasta)::timestamptz
  UNION ALL
  SELECT (d.creado_en AT TIME ZONE sqlc.arg(zona)::text)::date, l.producto_id, l.categoria_id,
    -- El neto acumulado hasta esta devolución menos el de las anteriores: así, si se
    -- devuelve todo en partes, los redondeos suman justo lo vendido.
    0, round((antes.monto + dl.monto) / (1 + l.alicuota_iva / 100), 2) - round(antes.monto / (1 + l.alicuota_iva / 100), 2),
    -dl.cantidad * l.costo_unitario
  FROM devoluciones d
  JOIN devolucion_lineas dl ON dl.negocio_id = d.negocio_id AND dl.devolucion_id = d.id
  JOIN venta_lineas l ON l.negocio_id = dl.negocio_id AND l.id = dl.venta_linea_id
  CROSS JOIN LATERAL (
    SELECT coalesce(sum(o.monto), 0) AS monto
    FROM devolucion_lineas o JOIN devoluciones od ON od.negocio_id = o.negocio_id AND od.id = o.devolucion_id
    WHERE o.negocio_id = dl.negocio_id AND o.venta_linea_id = dl.venta_linea_id AND od.numero < d.numero
  ) AS antes
  WHERE d.negocio_id = sqlc.arg(negocio_id)
    AND d.creado_en >= sqlc.arg(desde)::timestamptz AND d.creado_en < sqlc.arg(hasta)::timestamptz
)
SELECT date_trunc('month', l.dia)::date AS mes, l.producto_id, l.categoria_id,
  coalesce(sum(l.vendido * t.tasa), 0)::numeric AS ventas,
  coalesce(sum(l.devuelto * t.tasa), 0)::numeric AS devoluciones,
  coalesce(sum(l.costo * t.tasa), 0)::numeric AS costo,
  bool_or(t.tasa IS NULL)::bool AS sin_tasa
FROM lineas l LEFT JOIN tasas t ON t.dia = l.dia
GROUP BY 1, 2, 3;

-- name: SumarGastos :many
WITH tasas AS (
  SELECT unnest(sqlc.arg(dias)::date[]) AS dia, unnest(sqlc.arg(tasas)::numeric[]) AS tasa
)
SELECT date_trunc('month', g.fecha)::date AS mes,
  coalesce(sum(g.monto * t.tasa), 0)::numeric AS gastos,
  bool_or(t.tasa IS NULL)::bool AS sin_tasa
FROM gastos g LEFT JOIN tasas t ON t.dia = g.fecha
WHERE g.negocio_id = sqlc.arg(negocio_id) AND g.anulado_en IS NULL
  AND g.fecha >= sqlc.arg(desde) AND g.fecha < sqlc.arg(hasta)
GROUP BY 1;

-- name: SumarMedios :many
-- La plata que entró por cada medio, con IVA, menos la que se devolvió por ese
-- medio.
WITH tasas AS (
  SELECT unnest(sqlc.arg(dias)::date[]) AS dia, unnest(sqlc.arg(tasas)::numeric[]) AS tasa
), plata AS (
  SELECT (v.creado_en AT TIME ZONE sqlc.arg(zona)::text)::date AS dia, p.medio, p.monto
  FROM ventas v
  JOIN venta_pagos p ON p.negocio_id = v.negocio_id AND p.venta_id = v.id
  WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.anulado_en IS NULL
    AND v.creado_en >= sqlc.arg(desde)::timestamptz AND v.creado_en < sqlc.arg(hasta)::timestamptz
  UNION ALL
  SELECT (d.creado_en AT TIME ZONE sqlc.arg(zona)::text)::date, d.medio_reintegro, -d.total
  FROM devoluciones d
  WHERE d.negocio_id = sqlc.arg(negocio_id)
    AND d.creado_en >= sqlc.arg(desde)::timestamptz AND d.creado_en < sqlc.arg(hasta)::timestamptz
)
SELECT p.medio, coalesce(sum(p.monto * t.tasa), 0)::numeric AS monto
FROM plata p LEFT JOIN tasas t ON t.dia = p.dia
GROUP BY p.medio;

-- Reporte del día. Sin sucursal, son todas.

-- name: ExisteSucursal :one
SELECT EXISTS (SELECT FROM sucursales WHERE negocio_id = $1 AND id = $2);

-- name: ContarVentas :one
SELECT count(*) FROM ventas v
WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.anulado_en IS NULL
  AND v.creado_en >= sqlc.arg(desde) AND v.creado_en < sqlc.arg(hasta)
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR v.sucursal_id = sqlc.narg(sucursal_id));

-- name: MediosDelDia :many
WITH plata AS (
  SELECT p.medio, p.monto AS vendido, 0 AS devuelto
  FROM ventas v
  JOIN venta_pagos p ON p.negocio_id = v.negocio_id AND p.venta_id = v.id
  WHERE v.negocio_id = sqlc.arg(negocio_id) AND v.anulado_en IS NULL
    AND v.creado_en >= sqlc.arg(desde)::timestamptz AND v.creado_en < sqlc.arg(hasta)::timestamptz
    AND (sqlc.narg(sucursal_id)::uuid IS NULL OR v.sucursal_id = sqlc.narg(sucursal_id))
  UNION ALL
  SELECT d.medio_reintegro, 0, d.total
  FROM devoluciones d
  WHERE d.negocio_id = sqlc.arg(negocio_id)
    AND d.creado_en >= sqlc.arg(desde)::timestamptz AND d.creado_en < sqlc.arg(hasta)::timestamptz
    AND (sqlc.narg(sucursal_id)::uuid IS NULL OR d.sucursal_id = sqlc.narg(sucursal_id))
)
SELECT medio, sum(vendido)::numeric AS vendido, sum(devuelto)::numeric AS devuelto
FROM plata GROUP BY medio;
