-- +goose Up

-- Quién trabaja en cada negocio, con qué rol y en qué sucursal.
CREATE TABLE membresias (
  id          uuid PRIMARY KEY,
  negocio_id  uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  usuario_id  uuid NOT NULL REFERENCES usuarios (id),
  rol         text NOT NULL CHECK (rol IN ('dueno', 'encargado', 'empleado')),
  sucursal_id uuid, -- la clave foránea la agrega 0004, que crea sucursales
  baja_en     timestamptz,
  creado_por  uuid NOT NULL REFERENCES usuarios (id),
  creado_en   timestamptz NOT NULL DEFAULT now(),

  -- El dueño trabaja en todas las sucursales; los demás, en una fija.
  CHECK ((rol = 'dueno') = (sucursal_id IS NULL))
);

-- Una sola membresía activa por persona y negocio. Quien vuelve después de una
-- baja recibe una fila nueva.
CREATE UNIQUE INDEX membresias_activa ON membresias (negocio_id, usuario_id) WHERE baja_en IS NULL;
-- Un solo dueño activo por negocio.
CREATE UNIQUE INDEX membresias_un_dueno ON membresias (negocio_id) WHERE rol = 'dueno' AND baja_en IS NULL;
-- "Mis negocios" se busca por usuario, antes de saber el negocio.
CREATE INDEX membresias_usuario ON membresias (usuario_id);

ALTER TABLE membresias ENABLE ROW LEVEL SECURITY;
ALTER TABLE membresias FORCE  ROW LEVEL SECURITY;

-- Van separadas por comando a propósito. Con una sola política para todo, un
-- UPDATE podría tomar una membresía propia de otro negocio y moverla a este
-- (guía de RLS, sección 3.3).
CREATE POLICY membresias_ver ON membresias FOR SELECT
  USING (
    usuario_id = NULLIF(current_setting('app.usuario_id', true), '')::uuid
    OR negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid
  );

CREATE POLICY membresias_alta ON membresias FOR INSERT
  WITH CHECK (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

CREATE POLICY membresias_cambio ON membresias FOR UPDATE
  USING      (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid)
  WITH CHECK (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

-- Cambiar el rol o la sucursal es dar de baja e invitar de nuevo (ADR-0025).
GRANT SELECT, INSERT ON membresias TO app_api;
GRANT UPDATE (baja_en) ON membresias TO app_api;

-- Las políticas que faltaban, porque necesitan que exista membresias. Varias
-- políticas del mismo comando se combinan con OR: suman filas visibles.

-- El equipo activo del negocio actual.
CREATE POLICY usuarios_ver_equipo ON usuarios FOR SELECT
  USING (EXISTS (
    SELECT FROM membresias m
    WHERE m.usuario_id = usuarios.id
      AND m.negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid
      AND m.baja_en IS NULL
  ));

-- Los negocios donde trabaja la persona, para elegir uno al entrar.
CREATE POLICY negocios_ver_propios ON negocios FOR SELECT
  USING (EXISTS (
    SELECT FROM membresias m
    WHERE m.negocio_id = negocios.id
      AND m.usuario_id = NULLIF(current_setting('app.usuario_id', true), '')::uuid
      AND m.baja_en IS NULL
  ));
