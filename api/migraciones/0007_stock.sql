-- +goose Up

-- Cuánto hay de cada variante en cada sucursal, y su costo promedio. Es el
-- resultado de sumar movimientos_stock (ADR-0007). Solo se escribe desde
-- internal/modulos/inventario, siempre junto con un movimiento.
CREATE TABLE stock (
  negocio_id     uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id    uuid NOT NULL,
  variante_id    uuid NOT NULL,
  cantidad       numeric(12, 3) NOT NULL DEFAULT 0 CHECK (cantidad >= 0),
  costo_promedio numeric(14, 4) NOT NULL DEFAULT 0 CHECK (costo_promedio >= 0),
  minimo         numeric(12, 3) CHECK (minimo >= 0), -- para las alertas (RN-24)

  PRIMARY KEY (negocio_id, sucursal_id, variante_id),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id)
);

-- Por qué cambió el stock. Solo crece: app_api no tiene UPDATE.
CREATE TABLE movimientos_stock (
  id             uuid PRIMARY KEY,
  negocio_id     uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  -- El orden real de los cambios de cada variante. CACHE 1 no se cambia: con más,
  -- cada conexión se reserva un rango y el orden deja de ser el real (ADR-0028).
  orden          bigint GENERATED ALWAYS AS IDENTITY (CACHE 1),
  sucursal_id    uuid NOT NULL,
  variante_id    uuid NOT NULL,
  tipo           text NOT NULL CHECK (tipo IN ('carga_inicial', 'compra', 'anulacion_compra', 'venta',
                   'anulacion_venta', 'devolucion', 'ajuste', 'transferencia_salida', 'transferencia_entrada')),
  cantidad       numeric(12, 3) NOT NULL CHECK (cantidad <> 0), -- negativa si sale
  costo_unitario numeric(14, 4) NOT NULL CHECK (costo_unitario >= 0),
  -- La venta, compra, ajuste... que lo causó. Sin clave foránea: puede ser de
  -- varias tablas, y tipo dice de cuál.
  documento_id   uuid NOT NULL,
  creado_por     uuid NOT NULL REFERENCES usuarios (id),
  creado_en      timestamptz NOT NULL DEFAULT now(),

  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id)
);
CREATE INDEX movimientos_stock_variante ON movimientos_stock (negocio_id, sucursal_id, variante_id, orden);

-- hash_pedido, en todos los documentos: si llega el mismo ID con otro contenido,
-- es un error y no un reintento (ADR-0026).
CREATE TABLE compras (
  id               uuid PRIMARY KEY,
  negocio_id       uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id      uuid NOT NULL,
  numero           bigint NOT NULL,
  proveedor_id     uuid,
  total            numeric(14, 2) NOT NULL CHECK (total >= 0),
  hash_pedido      bytea NOT NULL,
  anulado_por      uuid REFERENCES usuarios (id),
  anulado_en       timestamptz,
  motivo_anulacion text,
  creado_por       uuid NOT NULL REFERENCES usuarios (id),
  creado_en        timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  UNIQUE (negocio_id, sucursal_id, numero),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, proveedor_id) REFERENCES proveedores (negocio_id, id),
  CHECK (num_nulls(anulado_por, anulado_en, motivo_anulacion) IN (0, 3))
);
CREATE INDEX compras_fecha ON compras (negocio_id, creado_en DESC, id DESC);

CREATE TABLE compra_lineas (
  id             uuid PRIMARY KEY,
  negocio_id     uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  compra_id      uuid NOT NULL,
  variante_id    uuid NOT NULL,
  cantidad       numeric(12, 3) NOT NULL CHECK (cantidad > 0),
  costo_unitario numeric(14, 4) NOT NULL CHECK (costo_unitario >= 0),

  UNIQUE (negocio_id, compra_id, variante_id),
  FOREIGN KEY (negocio_id, compra_id) REFERENCES compras (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id)
);

-- Un ajuste mal hecho se corrige con otro ajuste: no se anulan.
CREATE TABLE ajustes (
  id             uuid PRIMARY KEY,
  negocio_id     uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id    uuid NOT NULL,
  variante_id    uuid NOT NULL,
  cantidad       numeric(12, 3) NOT NULL CHECK (cantidad <> 0), -- negativa si falta mercadería
  costo_unitario numeric(14, 4) NOT NULL CHECK (costo_unitario >= 0),
  motivo         text NOT NULL CHECK (motivo IN ('merma', 'rotura', 'conteo', 'otro')),
  detalle        text NOT NULL DEFAULT '',
  hash_pedido    bytea NOT NULL,
  creado_por     uuid NOT NULL REFERENCES usuarios (id),
  creado_en      timestamptz NOT NULL DEFAULT now(),

  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id)
);
CREATE INDEX ajustes_fecha ON ajustes (negocio_id, creado_en DESC, id DESC);

-- Igual que los ajustes: una transferencia se deshace con otra al revés.
CREATE TABLE transferencias (
  id          uuid PRIMARY KEY,
  negocio_id  uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  origen_id   uuid NOT NULL,
  destino_id  uuid NOT NULL CHECK (destino_id <> origen_id),
  hash_pedido bytea NOT NULL,
  creado_por  uuid NOT NULL REFERENCES usuarios (id),
  creado_en   timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  FOREIGN KEY (negocio_id, origen_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, destino_id) REFERENCES sucursales (negocio_id, id)
);
CREATE INDEX transferencias_fecha ON transferencias (negocio_id, creado_en DESC, id DESC);

CREATE TABLE transferencia_lineas (
  id               uuid PRIMARY KEY,
  negocio_id       uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  transferencia_id uuid NOT NULL,
  variante_id      uuid NOT NULL,
  cantidad         numeric(12, 3) NOT NULL CHECK (cantidad > 0),
  costo_unitario   numeric(14, 4) NOT NULL CHECK (costo_unitario >= 0),

  UNIQUE (negocio_id, transferencia_id, variante_id),
  FOREIGN KEY (negocio_id, transferencia_id) REFERENCES transferencias (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id)
);

-- Cada carga por CSV. La primera de un negocio es gratis; las demás son de Pro.
CREATE TABLE importaciones (
  id          uuid PRIMARY KEY,
  negocio_id  uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id uuid NOT NULL,
  filas       int NOT NULL CHECK (filas > 0),
  hash_pedido bytea NOT NULL,
  creado_por  uuid NOT NULL REFERENCES usuarios (id),
  creado_en   timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id)
);
CREATE INDEX importaciones_negocio ON importaciones (negocio_id);

ALTER TABLE stock                ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE movimientos_stock    ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE compras              ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE compra_lineas        ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE ajustes              ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE transferencias       ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE transferencia_lineas ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE importaciones        ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY stock_del_negocio                ON stock                USING (negocio_id = negocio_actual());
CREATE POLICY movimientos_stock_del_negocio    ON movimientos_stock    USING (negocio_id = negocio_actual());
CREATE POLICY compras_del_negocio              ON compras              USING (negocio_id = negocio_actual());
CREATE POLICY compra_lineas_del_negocio        ON compra_lineas        USING (negocio_id = negocio_actual());
CREATE POLICY ajustes_del_negocio              ON ajustes              USING (negocio_id = negocio_actual());
CREATE POLICY transferencias_del_negocio       ON transferencias       USING (negocio_id = negocio_actual());
CREATE POLICY transferencia_lineas_del_negocio ON transferencia_lineas USING (negocio_id = negocio_actual());
CREATE POLICY importaciones_del_negocio        ON importaciones        USING (negocio_id = negocio_actual());

GRANT SELECT, INSERT ON stock, movimientos_stock, compras, compra_lineas, ajustes,
  transferencias, transferencia_lineas, importaciones TO app_api;
GRANT UPDATE (cantidad, costo_promedio, minimo) ON stock TO app_api;
GRANT UPDATE (anulado_por, anulado_en, motivo_anulacion) ON compras TO app_api;
