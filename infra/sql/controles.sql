-- Reglas que tienen que cumplirse siempre, sobre todos los negocios. Las corre el
-- test mensual de restauración (docs/guias/backups.md) y el CI después de usar la
-- app. Si alguna no se cumple, termina con error y dice cuántos casos hay.
--
--   psql "$URL" -v ON_ERROR_STOP=1 -f infra/sql/controles.sql
--
-- Hace falta un rol que saltee RLS: con app_api no se ve nada, y daría todo bien.

CREATE TEMP VIEW controles AS

SELECT 'hay usuarios, negocios y ventas para controlar' AS regla,
  (SELECT count(*) FROM (VALUES (1)) AS x WHERE NOT EXISTS (SELECT FROM usuarios) OR NOT EXISTS (SELECT FROM negocios) OR NOT EXISTS (SELECT FROM ventas)) AS fallas

UNION ALL
-- ADR-0007. FULL JOIN: también es una falla que falte una de las dos partes.
SELECT 'el stock es la suma de sus movimientos', count(*)
FROM stock s
FULL JOIN (SELECT negocio_id, sucursal_id, variante_id, sum(cantidad) AS cantidad FROM movimientos_stock GROUP BY 1, 2, 3) m
  USING (negocio_id, sucursal_id, variante_id)
WHERE COALESCE(s.cantidad, 0) <> COALESCE(m.cantidad, 0)

UNION ALL
SELECT 'el total de una venta es la suma de sus líneas', count(*)
FROM ventas v
LEFT JOIN (SELECT negocio_id, venta_id, sum(total) AS total, sum(importe) AS importe FROM venta_lineas GROUP BY 1, 2) l
  ON l.negocio_id = v.negocio_id AND l.venta_id = v.id
WHERE l.total IS DISTINCT FROM v.total OR l.importe IS DISTINCT FROM v.subtotal

UNION ALL
SELECT 'los pagos de una venta suman su total', count(*)
FROM ventas v
LEFT JOIN (SELECT negocio_id, venta_id, sum(monto) AS monto FROM venta_pagos GROUP BY 1, 2) p
  ON p.negocio_id = v.negocio_id AND p.venta_id = v.id
WHERE COALESCE(p.monto, 0) <> v.total

UNION ALL
SELECT 'el total de una devolución es la suma de sus líneas', count(*)
FROM devoluciones d
LEFT JOIN (SELECT negocio_id, devolucion_id, sum(monto) AS monto FROM devolucion_lineas GROUP BY 1, 2) l
  ON l.negocio_id = d.negocio_id AND l.devolucion_id = d.id
WHERE l.monto IS DISTINCT FROM d.total

UNION ALL
SELECT 'nadie devolvió más de lo que compró ni recibió más de lo que pagó', count(*)
FROM venta_lineas v
JOIN (SELECT negocio_id, venta_linea_id, sum(cantidad) AS cantidad, sum(monto) AS monto FROM devolucion_lineas GROUP BY 1, 2) d
  ON d.negocio_id = v.negocio_id AND d.venta_linea_id = v.id
WHERE d.cantidad > v.cantidad OR d.monto > v.total OR (d.cantidad = v.cantidad AND d.monto <> v.total)

UNION ALL
SELECT 'los comprobantes van corridos, sin saltos', count(*)
FROM contadores c
CROSS JOIN LATERAL (
  SELECT count(*) AS hay, COALESCE(max(numero), 0) AS ultimo
  FROM (
    SELECT numero FROM ventas WHERE c.tipo = 'venta' AND negocio_id = c.negocio_id AND sucursal_id = c.sucursal_id
    UNION ALL
    SELECT numero FROM devoluciones WHERE c.tipo = 'devolucion' AND negocio_id = c.negocio_id AND sucursal_id = c.sucursal_id
    UNION ALL
    SELECT numero FROM compras WHERE c.tipo = 'compra' AND negocio_id = c.negocio_id AND sucursal_id = c.sucursal_id
  ) AS n
) AS x
WHERE x.hay <> c.ultimo OR x.ultimo <> c.ultimo

UNION ALL
SELECT 'todo negocio tiene un dueño activo', count(*)
FROM negocios n
WHERE NOT EXISTS (SELECT FROM membresias m WHERE m.negocio_id = n.id AND m.rol = 'dueno' AND m.baja_en IS NULL);

SELECT * FROM controles;

DO $$
DECLARE
  mal text;
BEGIN
  SELECT string_agg(format('%s (%s)', regla, fallas), '; ') INTO mal FROM controles WHERE fallas > 0;
  IF mal IS NOT NULL THEN
    RAISE EXCEPTION 'no se cumple: %', mal;
  END IF;
END $$;
