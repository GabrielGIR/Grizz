# Notas de la API: el contrato de la primera entrega

> Qué define hoy [`openapi.yaml`](../../openapi.yaml), cómo leerlo y qué falta decidir antes de escribir el backend.
> El contrato se escribe antes que el código ([ADR-0006](../adr/0006-contrato-openapi.md)) y sigue las convenciones de [ADR-0015](../adr/0015-convenciones-api.md).
> Estado al 21/12/2026: cubre lo que usan el marco de la app, el dashboard y la venta ([ADR-0024](../adr/0024-app-con-api-simulada.md)). La API en Go todavía no existe: lo responde la [API simulada](app-web.md#7-la-api-simulada).

---

## 1. Dónde está y cómo se usa

- `openapi.yaml`, en la raíz del repo, OpenAPI 3.1. Versión `0.1.0`, servidor `/v1`.
- Autenticación: `Authorization: Bearer <access token de Auth0>` ([ADR-0010](../adr/0010-auth0.md), [ADR-0016](../adr/0016-identidad-usuarios-auth0.md)).
- Toda ruta con datos de un negocio lleva el header **`X-Negocio-Id`**. Las que no (`/me`) no lo llevan.
- La app genera sus tipos con `npm run api` (desde `client/`): `openapi-typescript` escribe `client/src/api/esquema.d.ts`, que se commitea. Cada cambio al contrato se regenera y se commitea junto.
- El backend generará sus handlers con `oapi-codegen` (modo strict-server) y validará cada pedido contra el contrato antes del handler ([ADR-0015](../adr/0015-convenciones-api.md)).

---

## 2. Convenciones

| Tema | Regla |
|------|-------|
| Montos | Texto decimal con hasta 2 decimales: `"4820000.00"`. Nunca números de coma flotante. Pueden ser negativos (una ganancia, lo que falta pagar). |
| Costos | Texto decimal con hasta 4 decimales. |
| Cantidades | Texto decimal con hasta 3 decimales: `"2"`, `"1.250"`. |
| Porcentajes | Texto con un decimal, sin el signo: `"12.7"`. |
| Meses | `AAAA-MM`. |
| Instantes | RFC 3339 en UTC: `"2026-11-14T20:42:00Z"`. |
| Ids | UUID v7 ([ADR-0009](../adr/0009-uuid-v7.md)). Lo que se crea lleva el id que genera el cliente: repetir el pedido devuelve lo ya creado (idempotencia). |
| Totales | Los calcula siempre el servidor. El cliente muestra los que recibe. |
| Paginación | Por cursor: `limite` (1 a 200, 50 por defecto) y `despues`; la respuesta trae `siguiente` o `null`. |
| Errores | `application/problem+json` (RFC 9457): `type`, `title`, `status` y, según el caso, `detail` o `variante_id`. |

---

## 3. Endpoints

| Método y ruta | Para qué | Quién | Respuestas |
|---------------|----------|-------|-----------|
| `GET /me` | El usuario y los negocios a los que pertenece, con su rol y su sucursal | Cualquiera con sesión | 200, 401 |
| `GET /me/permisos` | Plan, estado, funciones, límites, uso y rol en el negocio (CU-22) | Miembros | 200, 401, 403 |
| `GET /sucursales` | Sucursales activas | Miembros | 200, 403 |
| `GET /variantes` | Buscar qué vender por nombre, SKU o código de barras, con precio y stock en una sucursal (CU-12). Sin `buscar`, las más vendidas | Miembros, en su sucursal | 200, 403 |
| `GET /promociones` | Promociones vigentes y activas (RN-13, RN-14) | Miembros | 200 |
| `POST /ventas/vista-previa` | Calcular una venta sin registrarla | Quien vende | 200, 400, 402, 403, 422 |
| `POST /ventas` | Registrar una venta (CU-12) | Quien vende | 201, 200 si ya existía, 400, 402, 403, 409, 422 |
| `GET /ventas/{id}` | Una venta con lo necesario para su comprobante (CU-16) | Miembros; encargado y empleado, solo de su sucursal | 200, 403, 404 |
| `GET /dashboard` | El mes del negocio (CU-18) | Solo el dueño | 200, 402, 403, 422 |

`GET /me/permisos` devuelve:

- `rol` y `sucursal_id`: la sucursal fija del encargado o del empleado, `null` para el dueño.
- `plan`: `basico`, `pro`, `avanzado`, o `null` durante la prueba.
- `estado`: `en_prueba`, `activa`, `vencida` o `baja_solicitada`. Las dos últimas son solo lectura (RN-28, RN-30).
- `prueba_hasta` y `plan_vence_en`.
- `funciones`: las del plan, por ejemplo `ajuste_inflacion` o `exportar_excel` ([guía de permisos por plan](permisos-por-plan.md)).
- `limites` y `uso`, de sucursales y usuarios.

---

## 4. Cómo se calcula una venta

### 4.1 Vista previa y registro

1. Mientras se arma la venta, el cliente manda el borrador a `POST /ventas/vista-previa`. Lleva la sucursal, las líneas (variante, cantidad y, opcional, precio manual o promoción), los pagos y, opcional, una promoción por medio de pago.
2. La vista previa **no descuenta stock ni consume numeración**. Informa en la respuesta, sin rechazar el pedido, lo que se arregla en pantalla: si alcanza el stock (`alcanza`, `stock`) y cuánto falta pagar (`falta`, negativo si se pagó de más). Rechaza lo que hace imposible calcular: ver la sección 5.
3. Para cobrar, el cliente manda `POST /ventas` con el mismo borrador, el `id` de la venta (UUID v7 generado cuando se empezó a armar) y el `total` que mostró.
   - Si el total que calcula el servidor es otro (por ejemplo, porque cambió un precio), responde **409** y no registra nada.
   - Si ya existe una venta con ese `id`, responde **200** con la venta existente: reintentar el cobro no la duplica.
   - Si la registra, responde **201** con la venta, su número correlativo por sucursal (RN-18, `0001-00000319`) y lo que necesita el comprobante.

### 4.2 Qué significa cada monto

| Campo | En la línea | En el total |
|-------|-------------|-------------|
| `precio_lista` | Precio de lista por unidad | — |
| `precio_cobrado` | Por unidad, después de la promoción de la línea o del precio manual | — |
| `importe` | Cantidad × precio cobrado, con la promoción de la línea, **antes** del descuento por medio de pago. Es lo que muestra el comprobante. | — |
| `descuento_medio_pago` | Su parte del descuento por medio de pago (RN-15) | El descuento completo, o 0 |
| `total` | Importe menos su parte del descuento. La base de una devolución (RN-16) | Subtotal menos el descuento |
| `subtotal` | — | La suma de los importes |
| `pagado`, `falta` | — | Solo en la vista previa |

Ejemplo: una Cubierta 90/90-18 de $45.100 con "5 % pagando en efectivo" tiene importe $45.100, descuento $2.255 y total $42.845. El comprobante muestra la línea a $45.100 y el descuento una sola vez abajo.

### 4.3 Reglas que aplica

- **Precio manual** (RN-12): solo dueño y encargado. Un empleado que lo manda recibe 403. Una línea con precio manual no lleva promoción (RN-14). Un precio negativo da 422.
- **Promociones por línea** (RN-13, RN-14): la vista previa lista en `promociones` las vigentes que corresponden a cada línea, y la persona elige una. La pedida que no corresponde vuelve con `promocion_id: null`. En un "llevá N, pagá M", las unidades gratis son las de la misma línea.
- **Promoción por medio de pago** (RN-13): aplica si todos los pagos son de ese medio. `promocion_medio_aplica` dice si aplica; con la lista de pagos vacía, aplica. El descuento se reparte entre las líneas en proporción a su importe y el redondeo queda en la última (RN-15).
- **Stock por sucursal**: la vista previa lo informa. Al registrar, si no alcanza, responde 409 con `variante_id`.
- **Cantidades**: un producto por unidad no admite decimales (422). Una cantidad cero da 422.
- **Pagos** (RN-11): uno o más medios de la lista fija; al registrar, cada pago tiene que ser mayor que cero y la suma igual al total (422).
- **Sucursal**: encargado y empleado operan solo en la suya (403).
- **Cuenta en solo lectura** (RN-28): todo lo que no es `GET`, `HEAD` u `OPTIONS` responde 402, incluida la vista previa ([guía de permisos por plan](permisos-por-plan.md), sección 5).

---

## 5. El dashboard

`GET /dashboard?mes=2026-11&expresado=pesos`

- **`mes`** es opcional. Sin él, responde el mes en curso en la zona horaria del negocio (RN-03): el reloj del dispositivo no decide qué mes es. La respuesta dice cuál es (`mes`) y si está en curso (`en_curso`, `hasta`).
- **`expresado`** elige la unidad de todos los montos: `pesos` (de cada mes), `reales` (pesos del último mes con IPC, RN-21), `oficial` o `blue` (dólares, RN-22). Las tres últimas necesitan la función `ajuste_inflacion` (Pro); sin ella, **402**.
- Los montos ajustados son estimaciones y van en unidades enteras.
- `ipc.base` es el último mes con IPC publicado. `ipc.pendiente` dice si el mes pedido todavía no lo tiene: en ese caso queda en sus propios pesos.
- `resumen`: ventas, devoluciones, costo de lo vendido (neto de devoluciones), gastos, ganancia y margen sobre ventas netas (RN-19).
- `anterior`: el mes anterior completo, en la misma unidad, o `null`.
- `serie`: el mes pedido y los cinco anteriores.
- `por_producto` y `por_categoria`: margen bruto, sin gastos. `por_medio`: ventas por medio de pago.
- Otro rol: **403**. Un mes posterior al actual, o anterior al primero con datos del negocio: **422**.

---

## 6. Errores

| Código | Cuándo |
|--------|--------|
| 400 | El pedido no respeta el contrato: un monto, una cantidad o un id mal formados, un medio de pago que no existe, un cuerpo que no es JSON. Lo responde el validador de OpenAPI antes del handler. |
| 401 | Falta el token o venció. |
| 402 | El plan no incluye la función, o la cuenta está en solo lectura (vencida o baja pedida) y el método no es `GET`. |
| 403 | El rol no lo permite, la operación es sobre otra sucursal, o la persona no es parte del negocio. |
| 404 | No existe, o es de otro negocio: indistinguibles a propósito. |
| 409 | Conflicto: no alcanza el stock (con `variante_id`) o el total cambió. |
| 422 | Una regla de negocio: pagos que no suman el total, un pago en cero, promoción que no corresponde, cantidad decimal en un producto por unidad, precio negativo, mes sin datos. |
| 500 | Una falla del servidor. |

Lo que responde hoy la API simulada (`client/src/simulacion/servidor.ts`), con `type` igual a `https://grizz/problemas/<slug>`:

| Código | `type` | `title` |
|--------|--------|---------|
| 400 | `pedido-invalido` | El pedido no respeta el contrato de la API. (con `detail`: qué campo) |
| 401 | `token` | Tu sesión venció: volvé a entrar. |
| 402 | `solo-lectura` | La cuenta está vencida: elegí un plan para volver a vender. |
| 402 | `funcion-no-incluida` | La ganancia ajustada por inflación y en dólares es de Pro. |
| 403 | `sin-membresia` | No sos parte de ese negocio. |
| 403 | `rol` | Un empleado no puede cambiar el precio de lista. / El dashboard es solo del dueño. |
| 403 | `otra-sucursal` | Solo podés operar en tu sucursal. / Esa venta es de otra sucursal. |
| 404 | `no-existe` | Esa venta no existe. / La sucursal no existe. / No hay <método> <ruta> en la API. |
| 409 | `sin-stock` | No alcanza el stock de <producto>: queda 1 / quedan N. |
| 409 | `total` | El total cambió: revisá la venta antes de cobrar. |
| 422 | `validacion` | Hay un producto que no existe. / Una cantidad no puede ser cero. / <producto> se vende por unidad. / El precio de <producto> no puede ser negativo. / Cada pago tiene que ser mayor que cero. / No hay datos de ese mes. |
| 422 | `pagos` | Los pagos no suman el total. |
| 422 | `promocion` | La promoción por medio de pago no corresponde a estos pagos. |
| 500 | `interno` | Algo falló de nuestro lado. Probá de nuevo en un momento. |

La app muestra el `title` tal cual. Si no hay respuesta (sin conexión), muestra "No hay conexión con Grizz." y reintenta hasta dos veces. Una respuesta 4xx no se reintenta.

---

## 7. Cambios al contrato en esta entrega

Todos del 21/12/2026, en la rama `front-testing`:

1. **Primera versión**: `/me`, `/me/permisos`, `/sucursales`, `/variantes`, `/promociones`, `/ventas/vista-previa`, `/ventas`, `/ventas/{id}` y `/dashboard`.
2. **Importe por línea.** La línea tenía un solo monto, con el descuento por medio de pago ya restado: un producto de $100.000 cobrado en efectivo con 5 % aparecía en el comprobante a $95.000. Ahora cada línea trae `importe` (antes del descuento) y `total` (después). El total de la venta trae `subtotal` y `descuento_medio_pago`, y se quitó el campo `descuento`.
3. **`mes` opcional en `/dashboard`.** Antes la app calculaba el mes en curso con el reloj del dispositivo. Ahora lo decide el servidor, en la zona horaria del negocio. Se agregó la respuesta 422.
4. **402 y 403 alineados con la guía de permisos.** El contrato decía 403 cuando el plan no incluye una función; la [guía de permisos por plan](permisos-por-plan.md) (sección 4) y el [diseño del sistema](../arquitectura/diseno-del-sistema.md) (sección 4) dicen 402. Ahora es 402. La vista previa declara 402 para la cuenta en solo lectura, porque es un `POST`.
5. **Venta de otra sucursal: 403**, como dice el diseño del sistema para una operación sobre otra sucursal. La simulación respondía 404.
6. **400 declarado** en la vista previa y en el registro, y reglas de negocio descriptas en cada operación (precio negativo, pago en cero).
7. **Ejemplo de descripción de línea**: `Casco integral · M · Negro`, igual a como la arma el servidor (producto y valores separados por « · »).

---

## 8. Preguntas abiertas

Para decidir antes o durante el backend. Hoy la simulación responde lo que dice la columna del medio.

| Pregunta | Hoy | Por qué importa |
|----------|-----|-----------------|
| ¿Qué es `limites.sucursales`: las incluidas en el plan o el total con extras? | La simulación da 2 en todos los planes, también en Básico, que según la guía admite una sola. | Define qué muestra Plan y datos y cuándo se cobra una sucursal extra. |
| ¿`promocion_medio_aplica` vale `true` cuando todavía no hay pagos? | Sí. | El contrato dice "si aplica a los pagos cargados". Con `true`, el descuento se ve antes de elegir el medio. |
| ¿El descuento por medio de pago se reparte también sobre líneas con precio manual? | Sí, sobre todas. | RN-14 excluye solo la promoción de línea. |
| ¿Cómo funciona un "llevá N, pagá M" entre varias líneas o productos de distinto precio? | Solo dentro de cada línea. | RN-13 (supuesto) dice que las gratis son las de menor precio. |
| ¿Qué responde un mes pasado sin datos (antes del alta del negocio)? | 422 "No hay datos de ese mes." | La alternativa es 200 con ceros y `anterior: null`. |
| ¿Qué URIs y slugs lleva `type` en problem+json? | `https://grizz/problemas/<slug>`, inventados por la simulación. | Ningún ADR los define. Los textos de `title` tampoco están fijados. |
| ¿Qué función habilita los montos en dólares? | `ajuste_inflacion`, la misma que sin inflación. | La guía de permisos no tiene una función de dólares. |
| ¿Cotización por día o por mes? | La simulación usa el promedio del mes. | RN-22 pide la cotización de cada día. |
| ¿La vista previa debería quedar habilitada en solo lectura, como cálculo? | No: 402, como todo `POST`. | Es un cálculo que no escribe nada. Si se habilita, va como excepción en la guía de permisos. |
| ¿El mínimo de stock (RN-24) es por sucursal? | En los datos de ejemplo es uno por variante, y la API todavía no lo expone. | RN-24 lo pide por sucursal. |

---

## 9. Diferencias entre la simulación y la API real

- La simulación valida con patrones solo los cuerpos de la venta. La API real valida todos los pedidos (parámetros y headers incluidos) contra el contrato.
- La simulación no tiene el estado `baja_solicitada`, ni devoluciones, ni anulaciones (`anulado_en` siempre es `null`).
- `prueba_hasta` es el 8/1/2027 en prueba y el 1/7/2026 en los otros planes. Todo lo demás de `/me/permisos` sale de datos fijos.
- No hay paginación: `/variantes` devuelve hasta `limite` resultados y `siguiente: null`.
- Responde en la misma página, con una demora al azar de 90 a 250 ms. Nada persiste al recargar.
