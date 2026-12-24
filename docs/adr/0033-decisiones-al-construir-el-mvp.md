---
status: aceptada
date: 2026-12-24
---

# Decisiones tomadas al construir el MVP

Modifica [ADR-0001](0001-monolito-modular.md), [ADR-0006](0006-contrato-openapi.md), [ADR-0010](0010-auth0.md), [ADR-0013](0013-anulacion-compras-y-concurrencia-stock.md), [ADR-0014](0014-roles-y-endurecimiento-rls.md), [ADR-0018](0018-datos-externos-cotizaciones-ipc.md), [ADR-0023](0023-estado-suscripcion-y-solo-lectura.md), [ADR-0026](0026-ids-del-cliente-y-venta-idempotente.md), [ADR-0027](0027-tareas-programadas-reintentos-y-avisos.md) y [ADR-0031](0031-decisiones-del-esqueleto.md).

## Contexto y planteo del problema

Construir los 24 casos de uso obligó a definir muchos detalles que los requisitos y los ADR dejaban abiertos. Van juntos porque ninguno cambia la arquitectura. Lo que cambia **qué hace** el producto también está en los [requisitos](../requisitos/mvp.md).

Se tomaron en la rama `mvp`, sin consultarlas una por una. Las marcadas con ❓ son del negocio y conviene **confirmarlas**.

## Decisión

### Datos y concurrencia

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 1 | 0001 | `proveedores` es de `inventario`, no del núcleo | Solo lo usan las compras |
| 2 | 0026 | Los **documentos** (ventas, compras, gastos, ajustes, transferencias, devoluciones, importaciones) llevan el ID del cliente. En lo demás lo genera el servidor, salvo producto, negocio y sucursal, donde es opcional | Lo grave es duplicar una venta, no una categoría. Los tres opcionales tardan en crearse y conviene poder reintentarlos |
| 3 | 0026 | El `hash_pedido` incluye a **quién** lo manda. Un reintento devuelve lo ya registrado aunque la regla ya no se cumpla | Si el primer intento vendió la última unidad, el segundo tiene que decir «ya está», no «no hay stock» |
| 4 | 0013 | Se bloquea siempre en el mismo orden: negocio → sucursal → producto → stock. Mientras entra mercadería, nadie puede archivar ese producto | Con un orden fijo, dos operaciones cruzadas esperan en vez de trabarse. Sin el segundo bloqueo quedaba stock en un producto archivado |
| 5 | 0013 | Se usa `FOR NO KEY UPDATE` donde alcanza | `FOR UPDATE` choca con las claves foráneas: archivar una sucursal durante una compra terminaba en deadlock. Lo encontró un test |
| 6 | 0013 | Una compra con **cualquier** movimiento posterior de esa mercadería, incluido un ajuste, no se anula | El costo promedio ya se mezcló y no hay forma de separarlo |
| 7 | — | Los **ajustes y las transferencias no se anulan** ❓ | Se corrigen con otro en sentido contrario, que deja a la vista las dos cosas |
| 8 | — | Un conteo manda el **stock que se vio** (`stock_visto`). Si cambió mientras tanto, se rechaza | Si se vende una unidad entre que contás y guardás, el ajuste quedaría mal por uno sin que nadie se entere |
| 9 | — | Lo que vuelve al stock (una devolución o una anulación) **desarchiva** el producto | Mercadería que existe tiene que poder verse y venderse |
| 10 | 0014 | El negocio ve el nombre de quien **ya no trabaja** ahí. Cierra lo que ADR-0031 dejó abierto | «Lo que registró sigue a su nombre» (CU-04) |
| 11 | — | Los nombres se ordenan y comparan con las reglas del español (`es-x-icu`) | Para que «ñandú» y «árbol» queden donde alguien los busca |

### API

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 12 | 0006 | **Un solo contrato**, `api/openapi.yaml`. De ahí salen los tipos de Go y los de la app, y el CI falla si no coinciden | La rama `front-testing` tenía el suyo, escrito antes que la API |
| 13 | — | La vista previa de una venta y su registro usan **el mismo cálculo** | Si fueran dos, algún día el total de la pantalla y el cobrado no coincidirían |
| 14 | — | Los errores de contrato (`400`) llegan **en español**, y el motivo técnico va solo al log | El texto de la librería está en inglés y habla de esquemas |
| 15 | — | Un caracter que Postgres no acepta da `400`, y un número que no entra en la columna, `422` | Antes eran un `500`: parecían un error nuestro |
| 16 | — | Un test recorre **todos los endpoints con cada rol**, y falla si aparece uno que no está clasificado | Olvidarse de un permiso no se nota mirando el código. Así no se puede agregar un endpoint sin decir quién lo usa |
| 17 | — | Los tests usan Docker, o el Postgres que diga `GRIZZ_PRUEBAS_PG` | Para correrlos donde no hay Docker |

### Plan y cuenta

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 18 | 0023, 0031 | El plan que elige el dueño queda **pendiente** en `negocios.plan_elegido` hasta que llega el pago. `grizz-admin pendientes` los lista. Elegir otro pisa el anterior | La API no puede escribir `plan`. Así se sabe a quién falta cobrarle |
| 19 | 0018, 0023 | La purga **no borra** a quien ya eligió un plan ❓ | Quiere pagar: no se le borran los datos por una demora nuestra. Queda en `pendientes` a la vista |
| 20 | 0023 | La condición de la purga está en Go (`planes.SeBorraEn`), no en SQL | Es la misma cuenta que ve el dueño en la app. En SQL serían dos versiones de la misma regla |
| 21 | — | `activar-plan` rechaza el pago si lo que el negocio usa no entra en el plan | Evita activar un Básico con tres sucursales abiertas |
| 22 | — | La **prueba gratis se puede repetir** si alguien pide la baja y espera 30 días ❓ | Al purgarlo se borra todo rastro de esa persona. Guardar un registro solo para impedirlo es retener datos de quien pidió que los borremos |
| 23 | — | Con la cuenta vencida **no se puede dar de baja a un empleado**, salvo al elegir plan ❓ | Es lo que dice ADR-0023. Conviene revisarlo: el dueño no puede sacarle el acceso a alguien que se fue mal |

### Importar y exportar

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 24 | — | La **primera importación confirmada es gratis** y las demás son de Pro, con el mismo tope de 5.000 filas para todos ❓ | Es la propuesta por defecto de D-6. El límite que está anotado en el vault todavía no se copió |
| 25 | — | `1.234` y `1,234` en un precio o un costo son un **error**, no una suposición | Pueden ser mil doscientos o uno con veintitrés. Adivinar mal ensucia el costo de todo el stock |
| 26 | — | El precio importado rige en **todas las sucursales**. El stock entra solo en la elegida | Es la carga inicial: casi siempre hay una sola |
| 27 | — | La exportación es un `.zip` con un CSV por tabla, armado en el momento, de hasta **4,5 MB**. Si no entra, se pide y se saca con `grizz-admin exportar`, sin tope. Cierra C-5 de la [revisión](../revisiones/2026-12-21-revision-backend.md) | Lambda no puede responder más de 6 MB. Guardar archivos en S3 y mandar links es una pieza más para un caso que hoy no existe |
| 28 | — | Los CSV van con `;` y coma decimal | Es como los abre un Excel en español, sin asistente |

### Números

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 29 | — | El margen por producto se calcula sobre los montos **ya redondeados** de cada línea | Así la suma de la tabla da exacto el total de arriba |
| 30 | — | El Excel sale en pesos y sin documentos anulados | Es para trabajar los números, no para auditar. Lo anulado está en la exportación completa |
| 31 | 0027 | Una cotización se guarda en el día en que **cotizó**, y el respaldo completa solo los últimos 7 días | Un domingo, la fuente sigue mandando la del viernes |
| 32 | — | Se aceptan ventas de $0 y costos de $0 ❓ | Regalos, muestras y bonificaciones existen |
| 33 | — | El encargado ve los **nombres** de todas las sucursales abiertas, no sus datos | Los necesita para transferir |

### App

| # | Modifica | Qué se hizo | Por qué |
|---|----------|-------------|---------|
| 34 | — | La app sale de `front-testing`, **sin su API simulada** | Con la API real, la simulada era una segunda versión de las reglas para mantener |
| 35 | — | **No funciona sin conexión**: si se corta internet, lo dice. No guarda ventas para mandar después | Una venta encolada puede vender stock que ya no hay. Lo que se estaba cargando no se pierde: queda en esa pestaña |
| 36 | 0026 | El ID de un documento nace al mandarlo, y se conserva hasta **saber el resultado** | Si la respuesta se pierde, el reintento lleva el mismo ID y no duplica |
| 37 | 0010 | Se usa `@auth0/auth0-spa-js` y no `auth0-react`. El token vive **en memoria**, no en `localStorage` | Un script malicioso no lo puede leer. La librería de React no aportaba nada que faltara |
| 38 | — | En el mostrador, **escribir en cualquier lado va al buscador** | Un lector de códigos es un teclado: no se puede depender de que el cursor esté en su lugar. Los demás campos siguen funcionando igual |
| 39 | — | Si un precio cambió entre la vista previa y el cobro, no se cobra: se avisa y se muestra el total nuevo | El cliente ya escuchó un número |

## Preguntas de ADR-0031 que quedaron cerradas

| Pregunta | Respuesta |
|----------|-----------|
| Nombre de quien ya no trabaja | Decisión 10 |
| Dónde va el plan elegido sin pagar | Decisión 18 |
| `request_id` de API Gateway | [ADR-0032](0032-publicacion-y-operacion-en-aws.md), decisión 11 |
| Test de la clave JSON repetida ([ADR-0024](0024-versiones-minimas-validacion.md)) | Hecho: `TestUnCampoRepetidoNoEsquivaElContrato` |

### Consecuencias

- 👍 Cada decisión de concurrencia tiene un test que hace competir a dos operaciones de verdad, contra un Postgres real.
- 👍 Los 24 casos de uso se pueden usar de punta a punta en una compu, sin cuentas externas.
- 👎 Sin conexión no se vende. Si resulta un problema real, es un cambio grande.
- 👎 Quien se registra con email y contraseña figura con su email en lugar de un nombre, hasta que haya un dominio propio ([guía para publicar](../guias/publicar.md)).
