-- +goose Up

-- Una promoción creada no cambia sus condiciones: así una venta vieja siempre
-- explica su precio. Solo se activa, se desactiva, se acorta o se archiva.
CREATE TABLE promociones (
  id                uuid PRIMARY KEY,
  negocio_id        uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id       uuid, -- vacía: rige en todas
  nombre            text COLLATE "es-x-icu" NOT NULL CHECK (btrim(nombre) <> ''),
  tipo              text NOT NULL CHECK (tipo IN ('porcentaje', 'cantidad', 'medio_pago')),
  porcentaje        numeric(5, 2) CHECK (porcentaje > 0 AND porcentaje <= 100),
  lleva             int,
  paga              int CHECK (paga >= 1),
  combina_variantes boolean, -- un talle S y un talle M cuentan juntos
  gratis            text CHECK (gratis IN ('menor_precio', 'mayor_precio')),
  medio_pago        text CHECK (medio_pago IN ('efectivo', 'debito', 'credito', 'transferencia', 'mercado_pago', 'otro')),
  -- Días completos, en la zona del negocio. Los dos incluidos.
  desde             date NOT NULL,
  hasta             date NOT NULL,
  activa            boolean NOT NULL DEFAULT true,
  archivado_en      timestamptz,
  creado_por        uuid NOT NULL REFERENCES usuarios (id),
  creado_en         timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  CHECK (hasta >= desde),
  CHECK (lleva > paga),
  -- Cada tipo usa sus columnas y deja vacías las demás.
  CHECK (CASE tipo
    WHEN 'porcentaje' THEN porcentaje IS NOT NULL AND num_nonnulls(lleva, paga, combina_variantes, gratis, medio_pago) = 0
    WHEN 'cantidad'   THEN num_nulls(lleva, paga, combina_variantes, gratis) = 0 AND num_nonnulls(porcentaje, medio_pago) = 0
    WHEN 'medio_pago' THEN num_nulls(porcentaje, medio_pago) = 0 AND num_nonnulls(lleva, paga, combina_variantes, gratis) = 0
  END)
);
CREATE INDEX promociones_negocio ON promociones (negocio_id, desde);

-- A qué se aplica cada promoción de porcentaje o de cantidad.
CREATE TABLE promocion_productos (
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  promocion_id uuid NOT NULL,
  producto_id  uuid NOT NULL,
  PRIMARY KEY (negocio_id, promocion_id, producto_id),
  FOREIGN KEY (negocio_id, promocion_id) REFERENCES promociones (negocio_id, id),
  FOREIGN KEY (negocio_id, producto_id) REFERENCES productos (negocio_id, id)
);
CREATE TABLE promocion_categorias (
  negocio_id   uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  promocion_id uuid NOT NULL,
  categoria_id uuid NOT NULL,
  PRIMARY KEY (negocio_id, promocion_id, categoria_id),
  FOREIGN KEY (negocio_id, promocion_id) REFERENCES promociones (negocio_id, id),
  FOREIGN KEY (negocio_id, categoria_id) REFERENCES categorias (negocio_id, id)
);

CREATE TABLE ventas (
  id                   uuid PRIMARY KEY,
  negocio_id           uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id          uuid NOT NULL,
  numero               bigint NOT NULL,
  subtotal             numeric(14, 2) NOT NULL CHECK (subtotal >= 0),
  descuento_medio_pago numeric(14, 2) NOT NULL CHECK (descuento_medio_pago >= 0),
  total                numeric(14, 2) NOT NULL,
  promocion_medio_id   uuid,
  hash_pedido          bytea NOT NULL,
  anulado_por          uuid REFERENCES usuarios (id),
  anulado_en           timestamptz,
  motivo_anulacion     text,
  creado_por           uuid NOT NULL REFERENCES usuarios (id),
  creado_en            timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  UNIQUE (negocio_id, sucursal_id, numero),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, promocion_medio_id) REFERENCES promociones (negocio_id, id),
  CHECK (total = subtotal - descuento_medio_pago AND total >= 0),
  CHECK (num_nulls(anulado_por, anulado_en, motivo_anulacion) IN (0, 3))
);
CREATE INDEX ventas_fecha ON ventas (negocio_id, creado_en DESC, id DESC);

-- La línea guarda una foto de todo lo que explica la ganancia: precio, costo,
-- alícuota, producto y categoría. Un cambio posterior no mueve los meses pasados.
CREATE TABLE venta_lineas (
  id                   uuid PRIMARY KEY,
  negocio_id           uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  venta_id             uuid NOT NULL,
  orden                int NOT NULL, -- como se cargó, para el comprobante
  variante_id          uuid NOT NULL,
  producto_id          uuid NOT NULL,
  categoria_id         uuid NOT NULL,
  descripcion          text NOT NULL, -- "Casco integral · M · Negro"
  cantidad             numeric(12, 3) NOT NULL CHECK (cantidad > 0),
  precio_lista         numeric(14, 2) NOT NULL CHECK (precio_lista >= 0),
  precio_cobrado       numeric(14, 2) NOT NULL CHECK (precio_cobrado >= 0), -- por unidad, para mostrar
  promocion_id         uuid,
  importe              numeric(14, 2) NOT NULL CHECK (importe >= 0),
  descuento_medio_pago numeric(14, 2) NOT NULL DEFAULT 0 CHECK (descuento_medio_pago >= 0),
  total                numeric(14, 2) NOT NULL CHECK (total >= 0),
  alicuota_iva         numeric(4, 2) NOT NULL, -- 0 si el negocio es monotributista
  costo_unitario       numeric(14, 4) NOT NULL CHECK (costo_unitario >= 0),

  UNIQUE (negocio_id, id),
  UNIQUE (negocio_id, venta_id, orden),
  FOREIGN KEY (negocio_id, venta_id) REFERENCES ventas (negocio_id, id),
  FOREIGN KEY (negocio_id, variante_id) REFERENCES variantes (negocio_id, id),
  FOREIGN KEY (negocio_id, producto_id) REFERENCES productos (negocio_id, id),
  FOREIGN KEY (negocio_id, categoria_id) REFERENCES categorias (negocio_id, id),
  FOREIGN KEY (negocio_id, promocion_id) REFERENCES promociones (negocio_id, id),
  CHECK (total = importe - descuento_medio_pago),
  CHECK (promocion_id IS NULL OR descuento_medio_pago = 0) -- un solo descuento (RN-14)
);
CREATE INDEX venta_lineas_variante ON venta_lineas (negocio_id, variante_id);

CREATE TABLE venta_pagos (
  negocio_id uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  venta_id   uuid NOT NULL,
  medio      text NOT NULL CHECK (medio IN ('efectivo', 'debito', 'credito', 'transferencia', 'mercado_pago', 'otro')),
  monto      numeric(14, 2) NOT NULL CHECK (monto > 0),
  PRIMARY KEY (negocio_id, venta_id, medio),
  FOREIGN KEY (negocio_id, venta_id) REFERENCES ventas (negocio_id, id)
);

CREATE TABLE devoluciones (
  id              uuid PRIMARY KEY,
  negocio_id      uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  sucursal_id     uuid NOT NULL,
  venta_id        uuid NOT NULL,
  numero          bigint NOT NULL,
  medio_reintegro text NOT NULL CHECK (medio_reintegro IN ('efectivo', 'debito', 'credito', 'transferencia', 'mercado_pago', 'otro')),
  total           numeric(14, 2) NOT NULL CHECK (total >= 0),
  hash_pedido     bytea NOT NULL,
  creado_por      uuid NOT NULL REFERENCES usuarios (id),
  creado_en       timestamptz NOT NULL DEFAULT now(),

  UNIQUE (negocio_id, id),
  UNIQUE (negocio_id, sucursal_id, numero),
  FOREIGN KEY (negocio_id, sucursal_id) REFERENCES sucursales (negocio_id, id),
  FOREIGN KEY (negocio_id, venta_id) REFERENCES ventas (negocio_id, id)
);
CREATE INDEX devoluciones_fecha ON devoluciones (negocio_id, creado_en);
CREATE INDEX devoluciones_venta ON devoluciones (negocio_id, venta_id);

CREATE TABLE devolucion_lineas (
  id             uuid PRIMARY KEY,
  negocio_id     uuid NOT NULL REFERENCES negocios (id) ON DELETE CASCADE,
  devolucion_id  uuid NOT NULL,
  venta_linea_id uuid NOT NULL,
  cantidad       numeric(12, 3) NOT NULL CHECK (cantidad > 0),
  monto          numeric(14, 2) NOT NULL CHECK (monto >= 0),

  UNIQUE (negocio_id, devolucion_id, venta_linea_id),
  FOREIGN KEY (negocio_id, devolucion_id) REFERENCES devoluciones (negocio_id, id),
  FOREIGN KEY (negocio_id, venta_linea_id) REFERENCES venta_lineas (negocio_id, id)
);
CREATE INDEX devolucion_lineas_venta ON devolucion_lineas (negocio_id, venta_linea_id);

ALTER TABLE promociones          ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE promocion_productos  ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE promocion_categorias ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE ventas               ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE venta_lineas         ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE venta_pagos          ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE devoluciones         ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE devolucion_lineas    ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY promociones_del_negocio          ON promociones          USING (negocio_id = negocio_actual());
CREATE POLICY promocion_productos_del_negocio  ON promocion_productos  USING (negocio_id = negocio_actual());
CREATE POLICY promocion_categorias_del_negocio ON promocion_categorias USING (negocio_id = negocio_actual());
CREATE POLICY ventas_del_negocio               ON ventas               USING (negocio_id = negocio_actual());
CREATE POLICY venta_lineas_del_negocio         ON venta_lineas         USING (negocio_id = negocio_actual());
CREATE POLICY venta_pagos_del_negocio          ON venta_pagos          USING (negocio_id = negocio_actual());
CREATE POLICY devoluciones_del_negocio         ON devoluciones         USING (negocio_id = negocio_actual());
CREATE POLICY devolucion_lineas_del_negocio    ON devolucion_lineas    USING (negocio_id = negocio_actual());

GRANT SELECT, INSERT ON promociones, promocion_productos, promocion_categorias, ventas,
  venta_lineas, venta_pagos, devoluciones, devolucion_lineas TO app_api;
GRANT UPDATE (activa, hasta, archivado_en) ON promociones TO app_api;
GRANT UPDATE (anulado_por, anulado_en, motivo_anulacion) ON ventas TO app_api;
