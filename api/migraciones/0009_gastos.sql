-- +goose Up

CREATE TABLE gasto_categorias (
  id           uuid PRIMARY KEY,
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  nombre       text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  archivado_en timestamptz,
  creado_por   uuid NOT NULL REFERENCES usuarios (id),
  creado_en    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (negocio_id, id)
);
CREATE UNIQUE INDEX gasto_categorias_nombre ON gasto_categorias (negocio_id, lower(nombre));

CREATE TABLE gastos (
  id               uuid PRIMARY KEY,
  negocio_id       uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id      uuid, -- vacía: es de todo el negocio
  categoria_id     uuid NOT NULL,
  fecha            date NOT NULL, -- la que carga la persona: decide el mes (RN-20)
  descripcion      text NOT NULL DEFAULT '',
  monto            numeric(14, 2) NOT NULL CHECK (monto > 0),
  hash_pedido      bytea NOT NULL,
  anulado_por      uuid REFERENCES usuarios (id),
  anulado_en       timestamptz,
  motivo_anulacion text,
  creado_por       uuid NOT NULL REFERENCES usuarios (id),
  creado_en        timestamptz NOT NULL DEFAULT now(),

  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, categoria_id) REFERENCES gasto_categorias (negocio_id, id),
  CHECK (num_nulls(anulado_por, anulado_en, motivo_anulacion) IN (0, 3))
);
CREATE INDEX gastos_fecha ON gastos (negocio_id, fecha);

ALTER TABLE gasto_categorias ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE gastos           ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY gasto_categorias_del_negocio ON gasto_categorias USING (negocio_id = negocio_actual());
CREATE POLICY gastos_del_negocio           ON gastos           USING (negocio_id = negocio_actual());

GRANT SELECT, INSERT ON gasto_categorias, gastos TO app_api;
GRANT UPDATE (nombre, archivado_en) ON gasto_categorias TO app_api;
GRANT UPDATE (anulado_por, anulado_en, motivo_anulacion) ON gastos TO app_api;
