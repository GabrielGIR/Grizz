-- === El negocio ===

-- name: BloquearUsuario :one
-- Deja pasar una sola alta por vez de cada persona. Devuelve la hora de la
-- transacción, que es la que queda en creado_en.
SELECT now()::timestamptz AS ahora FROM usuarios WHERE id = $1 FOR NO KEY UPDATE;

-- name: YaCreoOtro :one
-- No filtra por negocio_id a propósito: pregunta por la persona. RLS le deja ver
-- todas sus membresías, también las dadas de baja.
SELECT EXISTS (SELECT FROM membresias WHERE usuario_id = $1 AND rol = 'dueno');

-- name: YaCreoEste :one
SELECT EXISTS (SELECT FROM membresias WHERE usuario_id = $1 AND negocio_id = $2 AND rol = 'dueno');

-- name: CrearNegocio :exec
INSERT INTO negocios (id, nombre, zona_horaria, condicion_iva, prueba_hasta, creado_por)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: CrearGastoCategorias :exec
INSERT INTO gasto_categorias (id, negocio_id, nombre, creado_por)
SELECT unnest(sqlc.arg(ids)::uuid[]), sqlc.arg(negocio_id), unnest(sqlc.arg(nombres)::text[]), sqlc.arg(creado_por);

-- name: VerNegocio :one
SELECT id, nombre, zona_horaria, condicion_iva, creado_en FROM negocios WHERE id = $1;

-- name: CambiarNegocio :exec
UPDATE negocios
SET nombre = coalesce(sqlc.narg(nombre), nombre), condicion_iva = coalesce(sqlc.narg(condicion_iva), condicion_iva)
WHERE id = $1;

-- name: BloquearNegocio :one
-- Los cambios de sucursales, equipo y plan de un negocio van de a uno: así dos a
-- la vez no pasan el tope.
--
-- Es FOR NO KEY UPDATE y no FOR UPDATE porque cada venta o compra, por su clave
-- foránea, toma FOR KEY SHARE sobre el negocio. FOR UPDATE las frenaría, y con
-- una venta en curso en la sucursal que se archiva quedarían las dos esperándose.
SELECT prueba_hasta, plan, plan_vence_en, baja_solicitada_en, sucursales_contratadas
FROM negocios WHERE id = $1 FOR NO KEY UPDATE;

-- name: Uso :one
-- Cuánto usa de lo que limita el plan. El dueño no cuenta (RN-26).
SELECT
  (SELECT count(*) FROM sucursales s WHERE s.negocio_id = $1 AND s.archivado_en IS NULL) AS sucursales,
  (SELECT count(*) FROM membresias m WHERE m.negocio_id = $1 AND m.baja_en IS NULL AND m.rol <> 'dueno') AS usuarios;

-- === Sucursales ===

-- name: CrearSucursal :exec
-- El número sigue al de la última, aunque esté archivada: ya está impreso en sus
-- comprobantes.
INSERT INTO sucursales (id, negocio_id, numero, nombre, creado_por)
SELECT sqlc.arg(id)::uuid, sqlc.arg(negocio_id)::uuid, coalesce(max(numero), 0) + 1, sqlc.arg(nombre)::text, sqlc.arg(creado_por)::uuid
FROM sucursales WHERE negocio_id = sqlc.arg(negocio_id);

-- name: CrearContadores :exec
INSERT INTO contadores (negocio_id, sucursal_id, tipo)
SELECT sqlc.arg(negocio_id)::uuid, sqlc.arg(sucursal_id)::uuid, unnest(ARRAY['venta', 'devolucion', 'compra']);

-- name: VerSucursal :one
SELECT id, nombre, numero, (archivado_en IS NOT NULL)::bool AS archivada FROM sucursales WHERE negocio_id = $1 AND id = $2;

-- name: ListarSucursales :many
SELECT id, nombre, numero, (archivado_en IS NOT NULL)::bool AS archivada FROM sucursales
WHERE negocio_id = $1
  AND (sqlc.narg(sucursal_id)::uuid IS NULL OR id = sqlc.narg(sucursal_id))
  AND (archivado_en IS NULL OR sqlc.arg(archivadas)::bool)
ORDER BY numero;

-- name: RenombrarSucursal :exec
UPDATE sucursales SET nombre = $3 WHERE negocio_id = $1 AND id = $2;

-- name: BloquearSucursales :many
-- Espera a que termine lo que se está cargando en ellas: acceso.Operar las tiene
-- FOR SHARE. Lo que venga después ya las ve archivadas. El orden evita que dos
-- pedidos se queden esperando entre sí.
SELECT id FROM sucursales
WHERE negocio_id = $1 AND id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id FOR UPDATE;

-- name: ArchivarSucursales :exec
UPDATE sucursales SET archivado_en = now()
WHERE negocio_id = $1 AND id = ANY(sqlc.arg(ids)::uuid[]) AND archivado_en IS NULL;

-- name: DesarchivarSucursal :exec
UPDATE sucursales SET archivado_en = NULL WHERE negocio_id = $1 AND id = $2;

-- === Equipo ===

-- name: CrearMembresia :exec
INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: YaEsMiembro :one
SELECT EXISTS (SELECT FROM membresias WHERE negocio_id = $1 AND usuario_id = $2 AND baja_en IS NULL);

-- name: Equipo :many
-- Los activos, con el dueño primero.
SELECT m.id, m.usuario_id, u.email, u.nombre, m.rol, m.sucursal_id, m.creado_en
FROM membresias m
JOIN usuarios u ON u.id = m.usuario_id
WHERE m.negocio_id = $1 AND m.baja_en IS NULL
ORDER BY m.rol <> 'dueno', lower(u.nombre), m.id;

-- name: Miembros :many
-- Esos, estén activos o no.
SELECT m.id, m.usuario_id, u.email, u.nombre, m.rol, m.sucursal_id, m.creado_en
FROM membresias m
JOIN usuarios u ON u.id = m.usuario_id
WHERE m.negocio_id = $1 AND m.id = ANY(sqlc.arg(ids)::uuid[]);

-- name: DarDeBaja :exec
UPDATE membresias SET baja_en = now()
WHERE negocio_id = $1 AND id = ANY(sqlc.arg(ids)::uuid[]) AND baja_en IS NULL AND rol <> 'dueno';

-- === Invitaciones ===

-- name: CrearInvitacion :exec
INSERT INTO invitaciones (id, negocio_id, token_hash, rol, sucursal_id, vence_en, creado_por)
VALUES ($1, $2, $3, $4, $5, now() + interval '7 days', $6);

-- name: VerInvitacion :one
SELECT id, rol, sucursal_id, vence_en, creado_en, (usada_en IS NOT NULL)::bool AS usada
FROM invitaciones WHERE negocio_id = $1 AND id = $2;

-- name: InvitacionesPendientes :many
SELECT id, rol, sucursal_id, vence_en, creado_en, (usada_en IS NOT NULL)::bool AS usada FROM invitaciones
WHERE negocio_id = $1 AND usada_en IS NULL AND revocada_en IS NULL AND vence_en > now()
ORDER BY creado_en DESC, id DESC;

-- name: RevocarInvitacion :exec
UPDATE invitaciones SET revocada_en = now()
WHERE negocio_id = $1 AND id = $2 AND usada_en IS NULL AND revocada_en IS NULL;

-- name: RevocarInvitacionesDe :exec
UPDATE invitaciones SET revocada_en = now()
WHERE negocio_id = $1 AND sucursal_id = ANY(sqlc.arg(sucursales)::uuid[]) AND usada_en IS NULL AND revocada_en IS NULL;

-- name: BloquearInvitacion :one
SELECT id, rol, sucursal_id, creado_por,
  (usada_en IS NOT NULL)::bool AS usada, (revocada_en IS NOT NULL)::bool AS revocada, vence_en <= now() AS vencida
FROM invitaciones WHERE negocio_id = $1 AND token_hash = $2 FOR UPDATE;

-- name: UsarInvitacion :exec
UPDATE invitaciones SET usada_en = now(), usada_por = $3 WHERE negocio_id = $1 AND id = $2;

-- === Plan ===

-- name: PlanElegido :one
SELECT plan_elegido, sucursales_elegidas, plan_elegido_en FROM negocios WHERE id = $1;

-- name: ElegirPlan :exec
UPDATE negocios SET plan_elegido = $2, sucursales_elegidas = $3, plan_elegido_en = now() WHERE id = $1;

-- name: PedirBaja :one
-- Repetirlo no corre la fecha del borrado.
UPDATE negocios SET baja_solicitada_en = coalesce(baja_solicitada_en, now()) WHERE id = $1 RETURNING baja_solicitada_en;

-- name: CancelarBaja :exec
UPDATE negocios SET baja_solicitada_en = NULL WHERE id = $1;
