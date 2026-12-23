-- +goose Up

-- El negocio del request. Las políticas de acá en adelante la usan para no
-- repetir la expresión; Postgres la reemplaza por su cuerpo al planificar.
CREATE FUNCTION negocio_actual() RETURNS uuid
  LANGUAGE sql STABLE
  RETURN NULLIF(current_setting('app.negocio_id', true), '')::uuid;

-- El número de la sucursal es la primera parte del comprobante: 0002-00000142.
ALTER TABLE sucursales ADD COLUMN numero int CHECK (numero > 0);
UPDATE sucursales s SET numero = n.numero
FROM (SELECT id, row_number() OVER (PARTITION BY negocio_id ORDER BY creado_en, id) AS numero FROM sucursales) n
WHERE n.id = s.id;
ALTER TABLE sucursales ALTER COLUMN numero SET NOT NULL;
ALTER TABLE sucursales ADD UNIQUE (negocio_id, numero);

-- Correlativos por sucursal. La fila se bloquea al sumar, así dos ventas
-- simultáneas nunca reciben el mismo número (ADR-0009).
CREATE TABLE contadores (
  negocio_id  uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id uuid NOT NULL,
  tipo        text NOT NULL CHECK (tipo IN ('venta', 'devolucion', 'compra')),
  ultimo      bigint NOT NULL DEFAULT 0,

  PRIMARY KEY (negocio_id, sucursal_id, tipo),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id)
);
INSERT INTO contadores (negocio_id, sucursal_id, tipo)
SELECT s.negocio_id, s.id, t.tipo FROM sucursales s, unnest(ARRAY['venta', 'devolucion', 'compra']) AS t (tipo);

ALTER TABLE contadores ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY contadores_del_negocio ON contadores USING (negocio_id = negocio_actual());
GRANT SELECT, INSERT ON contadores TO app_api;
GRANT UPDATE (ultimo) ON contadores TO app_api;

-- Links para sumar gente (RN-25). El token no se guarda, solo su hash: quien lea
-- la base no puede usar una invitación.
CREATE TABLE invitaciones (
  id          uuid PRIMARY KEY,
  negocio_id  uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  token_hash  bytea NOT NULL UNIQUE,
  rol         text NOT NULL CHECK (rol IN ('encargado', 'empleado')),
  sucursal_id uuid NOT NULL,
  vence_en    timestamptz NOT NULL,
  usada_en    timestamptz,
  usada_por   uuid REFERENCES usuarios (id),
  revocada_en timestamptz,
  creado_por  uuid NOT NULL REFERENCES usuarios (id),
  creado_en   timestamptz NOT NULL DEFAULT now(),

  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  CHECK ((usada_en IS NULL) = (usada_por IS NULL)),
  CHECK (usada_en IS NULL OR revocada_en IS NULL)
);
CREATE INDEX invitaciones_negocio ON invitaciones (negocio_id, creado_en);

ALTER TABLE invitaciones ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY invitaciones_del_negocio ON invitaciones USING (negocio_id = negocio_actual());
GRANT SELECT, INSERT ON invitaciones TO app_api;
GRANT UPDATE (usada_en, usada_por, revocada_en) ON invitaciones TO app_api;

-- El negocio ve el nombre de cualquiera que haya trabajado ahí, aunque ya no
-- esté: lo que registró sigue a su nombre (CU-04). Antes pedía baja_en IS NULL.
DROP POLICY usuarios_ver_equipo ON usuarios;
CREATE POLICY usuarios_ver_equipo ON usuarios FOR SELECT
  USING (EXISTS (
    SELECT FROM membresias m
    WHERE m.usuario_id = usuarios.id AND m.negocio_id = negocio_actual()
  ));

-- El plan que el dueño eligió y todavía no se activó. Lo activa grizz-admin
-- cuando llega el pago; la API sigue sin poder tocar plan ni plan_vence_en.
ALTER TABLE negocios
  ADD COLUMN plan_elegido        text CHECK (plan_elegido IN ('basico', 'pro', 'avanzado')),
  ADD COLUMN sucursales_elegidas int CHECK (sucursales_elegidas >= 1),
  ADD COLUMN plan_elegido_en     timestamptz,
  ADD CHECK (num_nulls(plan_elegido, sucursales_elegidas, plan_elegido_en) IN (0, 3));
GRANT UPDATE (plan_elegido, sucursales_elegidas, plan_elegido_en) ON negocios TO app_api;
