-- name: FijarContexto :exec
-- Fija una variable que leen las políticas de RLS. El true la hace local a la
-- transacción: con el pooler, un valor de sesión pasaría a otro negocio.
SELECT set_config(sqlc.arg(variable)::text, sqlc.arg(valor)::text, true);

-- name: CrearUsuario :execrows
-- Sin nombrar una columna, ON CONFLICT cubre todos los UNIQUE. Con (auth0_sub),
-- dos primeros requests simultáneos de la misma persona podían chocar por el
-- email y parecer una cuenta repetida.
INSERT INTO usuarios (id, auth0_sub, email, nombre)
VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING;

-- name: ActualizarUsuario :exec
UPDATE usuarios SET email = $2, nombre = $3 WHERE auth0_sub = $1;

-- name: UsuarioPorSub :one
SELECT id, email, nombre FROM usuarios WHERE auth0_sub = $1;

-- name: MembresiaActiva :one
SELECT rol, sucursal_id FROM membresias
WHERE negocio_id = $1 AND usuario_id = $2 AND baja_en IS NULL;
