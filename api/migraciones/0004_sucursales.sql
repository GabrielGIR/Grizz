-- +goose Up

CREATE TABLE sucursales (
  id           uuid PRIMARY KEY,
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  nombre       text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  archivado_en timestamptz,
  creado_por   uuid NOT NULL REFERENCES usuarios (id),
  creado_en    timestamptz NOT NULL DEFAULT now(),

  -- id ya es único: esto existe para que las demás tablas apunten a las dos
  -- columnas. Las claves foráneas no pasan por RLS, y con el id solo se podría
  -- apuntar a una sucursal de otro negocio.
  UNIQUE (negocio_id, id)
);

ALTER TABLE sucursales ENABLE ROW LEVEL SECURITY;
ALTER TABLE sucursales FORCE  ROW LEVEL SECURITY;

CREATE POLICY sucursales_del_negocio ON sucursales
  USING      (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid)
  WITH CHECK (negocio_id = NULLIF(current_setting('app.negocio_id', true), '')::uuid);

GRANT SELECT, INSERT ON sucursales TO app_api;
GRANT UPDATE (nombre, archivado_en) ON sucursales TO app_api;

-- La que quedó pendiente en 0003.
ALTER TABLE membresias ADD FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id);
