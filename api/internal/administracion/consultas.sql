-- app_migraciones saltea RLS: acá el WHERE es lo único que separa un negocio de
-- otro.

-- name: Negocios :many
SELECT * FROM negocios ORDER BY creado_en, id;

-- name: Negocio :one
SELECT * FROM negocios WHERE id = $1;

-- name: BloquearNegocio :one
-- La API también bloquea esta fila antes de sumar una sucursal o una persona, así
-- que lo que se cuente después no cambia hasta terminar.
SELECT * FROM negocios WHERE id = $1 FOR UPDATE;

-- name: EmailDelDueno :one
SELECT u.email FROM membresias m JOIN usuarios u ON u.id = m.usuario_id
WHERE m.negocio_id = $1 AND m.rol = 'dueno' AND m.baja_en IS NULL;

-- name: SucursalesActivas :many
SELECT nombre FROM sucursales WHERE negocio_id = $1 AND archivado_en IS NULL ORDER BY numero;

-- name: MiembrosActivos :many
-- Sin el dueño, que no cuenta para el límite (RN-26).
SELECT u.email FROM membresias m JOIN usuarios u ON u.id = m.usuario_id
WHERE m.negocio_id = $1 AND m.rol <> 'dueno' AND m.baja_en IS NULL ORDER BY m.creado_en, m.id;

-- name: ActivarPlan :one
UPDATE negocios SET
  -- Contratar termina la prueba: si no, seguiría siendo Pro hasta el final (RN-27).
  prueba_hasta = LEAST(prueba_hasta, sqlc.arg(ahora)::timestamptz),
  plan = sqlc.arg(plan)::text,
  plan_vence_en = sqlc.arg(vence)::timestamptz,
  sucursales_contratadas = sqlc.arg(sucursales),
  plan_elegido = NULL, sucursales_elegidas = NULL, plan_elegido_en = NULL,
  aviso_borrado_en = NULL -- para que un vencimiento futuro vuelva a avisar (ADR-0029)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: Pendientes :many
-- Quien pidió la baja no está: no hay que cobrarle.
SELECT n.id, n.nombre, n.zona_horaria, u.email, n.plan_elegido::text AS plan,
  n.sucursales_elegidas::int AS sucursales, n.plan_elegido_en::timestamptz AS desde
FROM negocios n
JOIN membresias m ON m.negocio_id = n.id AND m.rol = 'dueno' AND m.baja_en IS NULL
JOIN usuarios u ON u.id = m.usuario_id
WHERE n.plan_elegido IS NOT NULL AND n.baja_solicitada_en IS NULL
ORDER BY n.plan_elegido_en, n.id;

-- name: MarcarAviso :exec
UPDATE negocios SET aviso_borrado_en = sqlc.arg(ahora)::timestamptz WHERE id = sqlc.arg(id);

-- name: PersonasDelNegocio :many
-- También las que ya no trabajan ahí.
SELECT DISTINCT usuario_id FROM membresias WHERE negocio_id = $1;

-- name: BorrarNegocio :exec
-- Lo demás se va solo: todas las tablas tienen ON DELETE CASCADE hacia negocios.
DELETE FROM negocios WHERE id = $1;

-- name: BorrarUsuario :one
DELETE FROM usuarios WHERE id = $1 RETURNING auth0_sub;
