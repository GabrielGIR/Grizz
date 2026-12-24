# Diseño del sistema — Grizz (backend)

> Vista de conjunto. Las decisiones y sus motivos están en los [ADR](../adr/README.md); qué hace el producto, en los [requisitos del MVP](../requisitos/mvp.md). Este documento los une y no los repite.
> Escrito el 15/12/2026, antes del código. Revisado el 24/12/2026 contra lo que quedó construido en la rama `mvp` ([ADR-0032](../adr/0032-publicacion-y-operacion-en-aws.md) y [ADR-0033](../adr/0033-decisiones-al-construir-el-mvp.md)). La nube todavía no está creada.

---

## 1. Requisitos

**Funcionales**: [requisitos del MVP](../requisitos/mvp.md) (plantilla compra-venta, planes Básico y Pro, tres roles, casos de uso CU-01 a CU-24).

**No funcionales**

| Requisito | Objetivo |
|-----------|----------|
| Aislamiento entre negocios | Ninguna fuga, aunque una consulta olvide el filtro ([ADR-0004](../adr/0004-multi-tenant-rls.md), [ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md)) |
| Exactitud | Stock y plata exactos bajo concurrencia ([ADR-0007](../adr/0007-stock-movimientos-saldo.md), [ADR-0013](../adr/0013-anulacion-compras-y-concurrencia-stock.md)) |
| Latencia | p95 < 500 ms en caliente; el primer request tras inactividad puede tardar 2–4 s (Lambda + Neon fríos) |
| Disponibilidad | La de Lambda, API Gateway y Neon; sin redundancia propia |
| RPO | 6 h (ventana de Neon gratis) para errores recientes; 24 h ante desastre (dump diario) |
| RTO | Horas (restaurar un dump a mano) |
| Costo | ≈ US$0 sin clientes; alarma de presupuesto en US$10 |

**Restricciones**: una persona, en aprendizaje de Go; AWS `sa-east-1`; usuarios en Argentina.

**Carga estimada** *(supuesto)*: 500 negocios × 200 operaciones por día = 100.000 por día ≈ 1,2 req/s de promedio, ~15 req/s en el pico. Dos órdenes de magnitud por debajo de lo que exige pensar en escalar.

---

## 2. Vista de contenedores

```mermaid
flowchart LR
  U[Navegador] -->|HTTPS| AMP[Amplify Hosting<br/>SPA React, CDN<br/>app.dominio]
  U -->|login PKCE| A0[Auth0]
  U -->|HTTPS + JWT<br/>X-Negocio-Id| APIGW[API Gateway HTTP API<br/>api.dominio<br/>throttling global]
  APIGW --> L[Lambda arm64<br/>alias prod<br/>binario Go + Web Adapter]
  EB[EventBridge Scheduler<br/>2 por día] -->|/events| LD[Lambda datos-externos<br/>misma imagen]
  LD -->|cotizaciones, IPC| EXT[dolarapi.com<br/>argentinadatos.com<br/>datos.gob.ar]
  LD -->|app_datos| NEON
  L -->|JWKS en caché| A0
  L -->|TLS, pooler| NEON[(Neon Postgres 17<br/>sa-east-1)]
  L -.->|al arrancar| SSM[SSM Parameter Store]
  GHA[GitHub Actions] -->|migraciones; aviso y purga,<br/>2 por semana| NEON
  GHA -->|pg_dump diario, app_backup| S3[(S3 us-east-1<br/>Object Lock)]
  L --> CW[CloudWatch<br/>logs y alarmas] --> SNS[SNS → email]
```

**Qué hay y qué no**

| Pieza | Estado | Por qué |
|-------|--------|---------|
| Proxy inverso / gateway | API Gateway | TLS, dominio, throttling, CORS. No hace falta Nginx |
| Pooler de conexiones | El de Neon | Absorbe las conexiones cortas de Lambda. No hace falta RDS Proxy |
| Balanceador de carga | **No** | Lambda escala sola; un ALB cuesta ~US$16/mes fijos sin aportar nada |
| CDN | Amplify | Solo para la SPA; la API no es cacheable (datos por negocio) |
| WAF | **No** | HTTP API no lo admite directo. Revisar si hay abuso |
| Caché (Redis) | **No** | El volumen no lo justifica; Postgres con índices alcanza |
| Colas | **No** | Ningún proceso del MVP necesita correr después de responder |
| Tareas programadas | EventBridge Scheduler + GitHub Actions | Cotizaciones, IPC y purga de negocios ([ADR-0018](../adr/0018-datos-externos-cotizaciones-ipc.md)) |
| Envío de emails | Amazon SES, mínimo | Los emails de Auth0 (verificación y contraseña) y el aviso de borrado; nada más ([ADR-0029](../adr/0029-emails-ses-aviso-de-borrado.md)) |
| Monitoreo | CloudWatch + SNS | [ADR-0017](../adr/0017-observabilidad-y-operacion.md) |

---

## 3. Componentes del backend

Un repositorio, un módulo de Go con dos programas que corren en la nube y tres de ayuda ([ADR-0001](../adr/0001-monolito-modular.md), [ADR-0002](../adr/0002-go-net-http.md)):

```
api/
  cmd/api/main.go            arranque: config, pool, registro de módulos, http.Server
  cmd/datos-externos/        trae el dólar y el IPC (la otra Lambda, con app_datos)
  cmd/grizz-admin/           migrar, pendientes, estado, activar-plan, exportar, avisar, purgar
                             (con app_migraciones, nunca desde la API)
  cmd/demo/                  carga un comercio de ejemplo en la base local, usando la API
  cmd/token-local/           firma tokens para probar en la compu, sin Auth0
  openapi.yaml → generado    oapi-codegen (strict-server) + tipos
  migraciones/               goose, embebidas
  internal/
    plataforma/              db (EnNegocio, EnUsuario), auth, logs, errores problem+json, secretos
    nucleo/
      acceso/                quién es, qué puede y en qué sucursal: lo usan todos los demás
      negocios/              negocios, sucursales, equipo, invitaciones, elegir plan
      planes/                qué incluye cada plan y en qué estado está la cuenta (sin base)
      usuarios/  ventas/     ventas también tiene promociones y devoluciones
      analisis/              gastos, dashboard, reporte del día, Excel
      externos/              cotizaciones e IPC
    modulos/inventario/      catálogo, precios, stock, compras, proveedores, ajustes,
                             transferencias, importación
    exportacion/             el .zip con todos los datos de un negocio
    administracion/          lo que hace grizz-admin
    api/                     junta todo detrás de /v1
```

**Dueño de cada tabla**

| Paquete | Tablas |
|---------|--------|
| `nucleo` | `negocios`, `sucursales`, `usuarios`, `membresias`, `invitaciones`, `contadores`, `ventas`, `venta_lineas`, `venta_pagos`, `promociones`, `promocion_productos`, `promocion_categorias`, `devoluciones`, `devolucion_lineas`, `gastos`, `gasto_categorias`, `cotizaciones_dolar`, `ipc_mensual` |
| `inventario` | `categorias`, `productos`, `variantes`, `precios`, `stock`, `movimientos_stock`, `proveedores`, `compras`, `compra_lineas`, `ajustes`, `transferencias`, `transferencia_lineas`, `importaciones` |

- `compras` es del módulo `inventario`: comprar mercadería solo tiene sentido con stock. Un rubro sin inventario (peluquería) registra sus gastos en `gastos`.
- **Excepciones declaradas a "un módulo es dueño de sus tablas"**: `venta_lineas` y `devolucion_lineas` tienen `variante_id`, y las promociones guardan sus productos y categorías, con FK hacia tablas de `inventario`. La regla de ADR-0001 rige para el **código**: el núcleo guarda los IDs, pero no lee esas tablas. Lo que necesita lo pide por la interfaz `ventas.Inventario`, que el módulo implementa y `api.go` conecta: precios y alícuotas de las variantes, sacar mercadería (devuelve el costo de cada línea) y devolverla.
- Los límites entre paquetes se controlan con `depguard` en CI: `nucleo` no puede importar `modulos/...`, y un módulo no puede importar otro.

---

## 4. Camino de un request

```mermaid
sequenceDiagram
  participant C as Cliente
  participant G as API Gateway
  participant M as Middlewares
  participant DB as Postgres (app_api)
  C->>G: POST /v1/ventas (JWT, X-Negocio-Id)
  G->>M: evento → HTTP (Web Adapter)
  M->>M: 1. request_id + log 2. recover 3. MaxBytes 1 MB
  M->>M: 4. JWT (go-jwt-middleware v3) 5. validación OpenAPI
  M->>DB: BEGIN
  M->>DB: 6. set_config auth0_sub → usuario → usuario_id
  M->>DB: 7. membresía activa → rol y sucursal → set_config negocio_id
  M->>M: 8. plan: estado calculado; solo lectura si vencida o baja pedida (402)
  M->>DB: 9. handler: permiso del rol, sucursal propia, consultas sqlc en la tx
  M->>DB: COMMIT
  M-->>C: 201 / problem+json
```

- Todo request con datos de negocio corre en **una** transacción, incluidas las lecturas ([guía de RLS](../guias/rls.md), sección 4).
- **Rol y sucursal**: la membresía da el rol y, para encargado y empleado, su única sucursal. El permiso del rol se chequea al inicio de cada caso de uso con la [matriz de los requisitos](../requisitos/mvp.md#2-roles); una operación sobre otra sucursal responde `403`, y los listados (ventas, stock, precios, promociones, reportes) se filtran por su sucursal en la consulta.
- **Costos según el rol**: las respuestas a encargados y empleados no incluyen costos (`costo_unitario`, `costo_promedio`, márgenes). Se decide en un solo lugar del servidor, con esquemas separados en el contrato; el front no esconde nada.
- Las rutas sin negocio (`GET /v1/me`, que ya trae los negocios de la persona, `POST /v1/negocios` y aceptar una invitación) usan `EnUsuario`: pasos 6 y 9, sin 7 ni 8.
- Errores: `400` no cumple el contrato, `422` no cumple una regla, `401` token, `402` plan, `403` rol, sucursal o sin membresía, `404` no existe o es de otro negocio (indistinguibles a propósito), `409` conflicto de negocio (sin stock, anulación imposible, email ya usado, límite al bajar de plan), `410` invitación vencida, usada o revocada.

---

## 5. Flujos críticos

**Registrar una venta** (una transacción):

El orden importa ([ADR-0026](../adr/0026-ids-del-cliente-y-venta-idempotente.md)): primero lo que solo lee, después el número, después la cabecera, y recién entonces el stock. Antes de abrir la transacción, el ID del cliente se valida (UUID v7, a ±10 minutos de la hora del servidor).

1. Precios: el servidor toma el precio de lista de cada variante **en la sucursal de la venta** y valida cada promoción elegida (vigente, de esa sucursal o de todas, aplicable a esa línea). **Un solo descuento por línea**: promoción, descuento por medio de pago o precio manual, nunca dos. Una promoción de cantidad que combina variantes se evalúa sobre todas las líneas de su alcance. Un precio distinto del de lista sin promoción solo se acepta si el rol es encargado o dueño. El descuento por medio de pago se reparte entre las líneas sin otro descuento. Cada línea guarda la alícuota de IVA vigente (0 si el negocio es monotributista). **El total lo calcula el servidor**; el que manda el cliente solo se compara. El empleado no manda precios: solo variante, cantidad y promoción elegida; el servidor usa el precio de lista vigente.
2. Correlativo: `UPDATE contadores SET ultimo = ultimo + 1 ... RETURNING ultimo` ([ADR-0009](../adr/0009-uuid-v7.md)).
3. Cabecera: `INSERT ... ON CONFLICT (id) DO NOTHING`, con `hash_pedido`. Si no insertó: `ROLLBACK` y devolver la venta existente; si el hash es otro, `422`; si es de otro negocio, `409`.
4. Líneas ordenadas por `variante_id`; por cada una, el hook de inventario descuenta stock con el `UPDATE` condicional, inserta el movimiento y devuelve el `costo_promedio`, que se fija en `venta_lineas.costo_unitario` ([ADR-0013](../adr/0013-anulacion-compras-y-concurrencia-stock.md)).
5. Si alguna línea no tiene stock: `ROLLBACK` y `409` con la variante que falló.
6. Los pagos (`venta_pagos`) deben sumar el total.

**Devolución**: bloquea la venta (`SELECT ... FOR UPDATE`), verifica que la cantidad no supere lo vendido menos lo ya devuelto, calcula el reintegro con el precio cobrado por unidad de cada línea, y reingresa el stock al `costo_unitario` fijado en la venta (movimiento `devolucion`).

**Anular una venta**: solo hasta el último día del mes de la venta, en la zona del negocio (RN-17). `SELECT ... FROM ventas WHERE id = $1 FOR UPDATE`; después, en sentencias aparte, verificar que no tenga devoluciones y que siga en su mes; `UPDATE ventas SET anulado_*`; por cada línea, movimiento `anulacion_venta` que reingresa al costo fijado. La devolución toma el mismo bloqueo y verifica `anulado_en IS NULL`, así las dos no pueden pasar a la vez.

**Anular una compra**: rechazada si hubo salidas posteriores ([ADR-0013](../adr/0013-anulacion-compras-y-concurrencia-stock.md)).

**Transferencia**: salida en A y entrada en B en la misma transacción, bloqueando en orden `(sucursal_id, variante_id)`.

**Alta de negocio**: el ID se genera en Go, se fija como contexto, se inserta el negocio, la sucursal inicial, la membresía de dueño, los contadores y las categorías de gastos iniciales. **Prueba una por persona** (RN-27): se bloquea la fila del usuario (`SELECT ... FROM usuarios WHERE id = $1 FOR NO KEY UPDATE`, para que dos altas simultáneas no ganen dos pruebas) y se busca alguna membresía suya con rol `dueno`, incluso dada de baja. Si no hay, `prueba_hasta` = fin del día 30 en la zona horaria del negocio; si hay, `prueba_hasta` = `creado_en` (sin prueba). Si la purga borró sus negocios anteriores, se borraron también esas membresías y la persona vuelve a tener prueba. Pidiendo la baja son 30 días: se aceptó, porque impedirlo obligaría a guardar un registro de quien pidió que lo borren ([ADR-0033](../adr/0033-decisiones-al-construir-el-mvp.md), decisión 22).

**Invitación**:

- **Crear** (dueño): token aleatorio de 32 bytes; en la base se guarda solo su hash SHA-256, con rol, sucursal y `vence_en` = 7 días. El link es `app.dominio/invitacion#<negocio_id>.<token>`: el secreto va en el fragmento (después de `#`), que el navegador no manda al servidor, así no queda en el historial del hosting ni en sus logs. El navegador tampoco lo incluye en la cabecera `Referer`.
- **Aceptar** (`POST /v1/invitaciones/aceptar`, con el link en el cuerpo): `EnUsuario`, luego se fija `app.negocio_id` con el ID del link **solo para leer esa invitación** por el hash. Si está vigente y sin usar, se bloquea la fila del negocio, se cuentan las membresías activas sin el dueño ([guía de permisos](../guias/permisos-por-plan.md)), se inserta la membresía y se marca la invitación usada. Un hash que no existe responde `404`, igual que uno de otro negocio.

---

## 6. Modelo de datos

Todas las tablas: `id uuid` v7, `negocio_id` (salvo `usuarios`, `negocios` y los datos de referencia), RLS forzado, `creado_en`, `creado_por`. Índices empezando por `negocio_id`. FKs compuestas `(negocio_id, x_id)`; las que apuntan a `negocios` son `ON DELETE CASCADE` para la purga ([ADR-0018](../adr/0018-datos-externos-cotizaciones-ipc.md)).

`UPDATE` siempre por columna, nunca sobre la tabla entera: la lista exacta está en [ADR-0025](../adr/0025-permisos-por-columna.md). En esta tabla, «UPDATE» significa «UPDATE de algunas columnas».

| Tabla | Columnas clave | `app_api` puede |
|-------|----------------|-----------------|
| `negocios` | `nombre`, `plan`, `plan_vence_en`, `prueba_hasta`, `baja_solicitada_en` (el estado se calcula, [ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)), `zona_horaria`, `condicion_iva` (`monotributo`, `responsable_inscripto`), `sucursales_contratadas` (la fija `grizz-admin`), `plan_elegido`, `sucursales_elegidas` y `plan_elegido_en` (lo que el dueño eligió y falta cobrar), `aviso_borrado_en` (lo escribe `grizz-admin avisar`) | SELECT, INSERT, UPDATE |
| `usuarios` | `auth0_sub` UNIQUE, `email` UNIQUE, `nombre` | SELECT, INSERT, UPDATE |
| `membresias` | `usuario_id`, `rol` (`dueno`, `encargado`, `empleado`), `sucursal_id` (null para el dueño), `baja_en`; UNIQUE `(negocio_id, usuario_id) WHERE baja_en IS NULL` (quien vuelve tiene una membresía nueva) | SELECT, INSERT, UPDATE |
| `invitaciones` | `token_hash` UNIQUE, `rol`, `sucursal_id`, `vence_en`, `usada_en`, `usada_por`, `revocada_en` | SELECT, INSERT, UPDATE |
| `sucursales` | `nombre`, `archivado_en` | SELECT, INSERT, UPDATE |
| `contadores` | `sucursal_id`, `tipo`, `ultimo` | SELECT, INSERT, UPDATE |
| `categorias`, `gasto_categorias` | `nombre` UNIQUE por negocio, `archivado_en` | SELECT, INSERT, UPDATE |
| `productos` | `categoria_id`, `unidad`, `descripcion`, `atributos` (hasta 3 nombres), `alicuota_iva`, `archivado_en` | SELECT, INSERT, UPDATE |
| `variantes` | `producto_id`, `valores` (uno por atributo), `sku` y `codigo_barras` UNIQUE por negocio, `archivado_en` | SELECT, INSERT, UPDATE |
| `precios` | PK `(negocio_id, sucursal_id, variante_id)`, `precio` | SELECT, INSERT, UPDATE |
| `proveedores` | `nombre`, `archivado_en` | SELECT, INSERT, UPDATE |
| `promociones` | `sucursal_id` (null = todas, solo el dueño), `tipo` (`porcentaje`, `cantidad`, `medio_pago`), `porcentaje` o `lleva`/`paga`, `combina_variantes`, `gratis` (`menor_precio`, `mayor_precio`), `medio_pago`, alcance (`producto_id`s o `categoria_id`s), `desde`, `hasta`, `activa` | SELECT, INSERT, UPDATE |
| `stock` | PK `(negocio_id, sucursal_id, variante_id)`, `cantidad ≥ 0`, `costo_promedio ≥ 0`, `minimo` | SELECT, INSERT, UPDATE |
| `movimientos_stock` | `orden` identity, `tipo`, `cantidad` con signo, `costo_unitario`, documento de origen | SELECT, INSERT |
| `ventas`, `compras`, `gastos`, `ajustes`, `transferencias` | `sucursal_id`, `numero`, `total`, `hash_pedido`, `anulado_*` | SELECT, INSERT, UPDATE solo de `anulado_*` |
| `venta_lineas` | `variante_id`, `cantidad`, `precio_lista`, `precio_cobrado`, `promocion_id` o `descuento_medio_pago` (no los dos), `total`, `alicuota_iva`, `costo_unitario` | SELECT, INSERT |
| `venta_pagos` | `medio`, `monto`, `promocion_id` | SELECT, INSERT |
| `devoluciones`, `devolucion_lineas` | `venta_id`, `numero`, `medio_reintegro`, `total`; por línea `venta_linea_id`, `cantidad`, `monto` | SELECT, INSERT |
| `compra_lineas` | `variante_id`, `cantidad`, `costo_unitario` (sin IVA si el negocio es Responsable Inscripto) | SELECT, INSERT |
| `cotizaciones_dolar` | PK `(fecha, tipo)`, `compra`, `venta` | SELECT (escribe `app_datos`, [ADR-0028](../adr/0028-ajustes-menores-revision.md)) |
| `ipc_mensual` | PK `mes`, `indice` | SELECT (escribe `app_datos`) |

Nadie tiene `DELETE` salvo `app_migraciones`, que lo usa solo en la purga. Lo que "se borra" se archiva (`archivado_en`) o se da de baja (`baja_en`). `atributos` y `valores` son columnas de tipo lista; el alcance de una promoción, dos tablas puente.

---

## 7. Lo que queda fuera, y cuándo entra

| Qué | Entra cuando |
|-----|--------------|
| Importación CSV asincrónica | Si el límite de 2 MB / 5.000 filas no alcanza |
| Cobro automático (Mercado Pago) | Cuando el pago manual no escale; webhooks a una ruta sin JWT y con firma verificada |
| Más emails propios (aviso de fin de prueba, invitaciones) | Si los avisos dentro de la app no alcanzan; SES ya está configurado ([ADR-0029](../adr/0029-emails-ses-aviso-de-borrado.md)) |
| Permisos por plan en la base | Al necesitar excepciones por cliente ([guía de permisos](../guias/permisos-por-plan.md)) |
| Trazas (OpenTelemetry) | Si los logs no alcanzan para diagnosticar |
| Entorno de staging | Las migraciones se prueban en una branch de Neon creada por CI; un staging completo, si aparecen errores que solo se ven en la nube |

El resto de lo que no entra en el MVP está en los [requisitos](../requisitos/mvp.md#1-alcance).

---

## 8. Tests obligatorios en CI

Reunidos de los ADR y los requisitos. **Están todos.** Usan un Postgres real (testcontainers, o el de `GRIZZ_PRUEBAS_PG`), conectados como `app_api`:

1. Aislamiento entre dos negocios: leer, insertar, actualizar, FK hacia otro negocio ([guía de RLS](../guias/rls.md), sección 6).
2. Cobertura: toda tabla de `public` con RLS forzado, salvo la lista explícita ([ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md)).
3. `app_api` no es ni puede volverse un rol con `BYPASSRLS` ([ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md)), y no tiene `UPDATE` sobre ninguna tabla entera, ni `DELETE` ni `TRUNCATE` ([ADR-0025](../adr/0025-permisos-por-columna.md)).
4. Invariante de stock: `SUM(movimientos) = stock` ([ADR-0007](../adr/0007-stock-movimientos-saldo.md)).
5. Concurrencia: última unidad, orden inverso sin deadlock, anulación de compra con salidas posteriores ([ADR-0013](../adr/0013-anulacion-compras-y-concurrencia-stock.md)).
6. Matriz plan × función, bordes de la prueba y bajar de plan ([guía de permisos](../guias/permisos-por-plan.md)).
7. Matriz rol × acción de los [requisitos](../requisitos/mvp.md#2-roles) sobre **todos** los endpoints (falla si aparece uno sin clasificar), incluida la operación sobre otra sucursal (`403`), y ninguna respuesta a un empleado o encargado contiene costos.
8. Idempotencia: el mismo `POST /v1/ventas` dos veces, incluso concurrentes, crea una venta y descuenta stock una vez; mismo ID con otro cuerpo o con la hora corrida, `422` ([ADR-0026](../adr/0026-ids-del-cliente-y-venta-idempotente.md)).
9. Precios: un total manipulado por el cliente se rechaza; promociones fuera de vigencia, de otra sucursal, dos descuentos en la misma línea o de medio de pago con pago mixto se rechazan; el 2x1 que combina variantes regala las unidades que eligió quien lo creó (las más baratas o las más caras); la ganancia de un Responsable Inscripto sale sin IVA; el reparto del descuento suma exacto al centavo.
10. Devoluciones: no se devuelve más de lo vendido, incluso con dos devoluciones concurrentes de la misma venta.
11. Invitaciones: vencida, revocada, usada, de otro negocio y con el plan completo, incluso cuando el invitado es miembro de otros negocios ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)).
13. Estado de la suscripción en los bordes, y bajar de plan desde una cuenta vencida eligiendo qué se archiva ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)).
14. Una clave JSON repetida con otra capitalización no saltea la validación ([ADR-0024](../adr/0024-versiones-minimas-validacion.md)).
12. Código generado al día (`oapi-codegen`, `sqlc`) y `depguard`.

---

## 9. Decisiones abiertas

| Decisión | Propuesta por defecto | Quién decide |
|----------|------------------------|--------------|
| Versión de Postgres en Neon | 17. Los UUID se generan en Go, así que `uuidv7()` de la 18 no hace falta. Cambiarla obliga a actualizar el cliente de `pg_dump` | Técnica |
| Supuestos de los [requisitos](../requisitos/mvp.md) | Los nuevos están en el [plan de trabajo](../plan-de-trabajo.md#para-confirmar) | Negocio |
| Exportación de datos grande | Resuelto por ahora: hasta 4,5 MB desde la app, y sin tope con `grizz-admin exportar`. Si se vuelve común, las opciones están en la [bibliografía](../guias/bibliografia.md), sección 11 | Técnica |

---

## 10. Verificar antes de publicar

Los pasos están en la [guía para publicar](../guias/publicar.md).

| Qué | Cómo | Paso |
|-----|------|------|
| `app_migraciones` tiene `BYPASSRLS` **en el rol mismo**: en Postgres los atributos no se heredan por membresía, así que no alcanza con que sea miembro de `neon_superuser`. Si no lo tiene, las migraciones de datos afectan 0 filas | `SELECT rolbypassrls FROM pg_roles WHERE rolname = 'app_migraciones'` debe dar `true` | 1 |
| `app_migraciones` puede crear `app_backup` con `BYPASSRLS` ([ADR-0014](../adr/0014-roles-y-endurecimiento-rls.md)) | Correr `infra/sql/roles.sql` en una branch de Neon | 1 |
| `app_migraciones` puede otorgar `pg_read_all_data` a `app_backup`. Si no, usar la alternativa de [ADR-0031](../adr/0031-decisiones-del-esqueleto.md) | Lo prueba el mismo `infra/sql/roles.sql` | 1 |
| ID de la serie del IPC en datos.gob.ar; endpoints con historial del BCRA y de ArgentinaDatos ([ADR-0027](../adr/0027-tareas-programadas-reintentos-y-avisos.md)) | Consultarlos a mano | 9 |

## 11. Riesgos conocidos (no se actúa hasta que pasen)

| Riesgo | Cómo se ve si pasa | Qué hacer |
|--------|--------------------|-----------|
| La cuenta nueva de AWS no deja reservar concurrencia de 10 en Lambda ([ADR-0017](../adr/0017-observabilidad-y-operacion.md)) | El `terraform apply` falla al configurar la concurrencia reservada | Pedir el aumento de la cuota de concurrencia de Lambda en `sa-east-1` y, mientras tanto, quitar la concurrencia reservada y confiar en el throttling de API Gateway |
