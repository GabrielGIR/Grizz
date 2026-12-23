-- name: MisNegocios :many
-- Se hace antes de elegir un negocio: RLS deja ver las membresías de la persona
-- (app.usuario_id) y los negocios donde trabaja.
SELECT n.id, n.nombre, n.zona_horaria, m.rol, m.sucursal_id
FROM membresias m
JOIN negocios n ON n.id = m.negocio_id
WHERE m.usuario_id = $1 AND m.baja_en IS NULL
ORDER BY lower(n.nombre), n.id;
