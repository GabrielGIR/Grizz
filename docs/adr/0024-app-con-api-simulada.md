---
status: aceptada
date: 2026-12-21
---

# App web en `client/`, construida antes que la API contra el contrato y una API simulada

Aplica [ADR-0006](0006-contrato-openapi.md) y [ADR-0015](0015-convenciones-api.md). No cambia el deploy de [ADR-0011](0011-deploy-lambda-amplify.md).

## Contexto y planteo del problema

La landing está construida y la API todavía no existe. Las pantallas que se ven al iniciar sesión (el marco, el dashboard del dueño y la venta) definen qué tiene que devolver la API: conviene diseñarlas y probarlas antes de escribir el backend. Hacen falta datos que se comporten como los reales (roles, planes, stock, promociones, errores) sin un servidor, y una forma de que el dueño del producto las vea en vivo.

## Factores de decisión

- El front no se reescribe cuando llegue la API: mismos tipos, mismo cliente, mismas consultas.
- Las reglas que el contrato deja al servidor (totales, promociones, stock, permisos) se ven funcionando, no dibujadas.
- La vista previa corre en un frame aislado: sin service workers, sin `window.print` y sin servidor que reescriba rutas.
- Montos como texto decimal y totales del servidor (ADR-0015).

## Opciones consideradas

1. **Pantallas con datos fijos en los componentes.** Rápido, pero cada pantalla se rehace al conectar la API, y las reglas no se prueban.
2. **Contrato primero y Mock Service Worker (MSW).** Intercepta los pedidos en un service worker. Los service workers no corren en la vista previa.
3. **Contrato primero y un `fetch` simulado dentro de la página.** `openapi-fetch` acepta un `fetch` propio: la app llama a la API de siempre y una función responde con las reglas del MVP.

## Decisión

Opción 3.

- La app vive en `client/` (React 19, Vite, TypeScript, TanStack Query, React Router en modo librería), como preveía ADR-0006.
- El contrato es `openapi.yaml`, en la raíz. Esta entrega agrega `/me`, `/me/permisos`, `/sucursales`, `/variantes`, `/promociones`, `/ventas`, `/ventas/{id}` y `/dashboard`. `npm run api` genera `src/api/esquema.d.ts` con `openapi-typescript`, que se commitea (ADR-0006).
- **Vista previa de la venta**: `POST /ventas/vista-previa` recibe el borrador y devuelve el importe de cada línea, el descuento por medio de pago, el total y lo que falta pagar. La pantalla de venta solo muestra lo que vuelve, y para cobrar manda el `total` que vio: si el servidor calcula otro, responde 409 (ADR-0015). Cada línea trae su `importe` (antes del descuento por medio de pago) y su `total` (después, la base de una devolución): el comprobante muestra el importe, y el descuento por medio de pago va una sola vez abajo.
- La venta lleva su UUID v7 desde que se empieza a armar, así que reintentar el cobro no la duplica.
- `/dashboard` sin `mes` responde el mes en curso en la zona horaria del negocio: el reloj del dispositivo no decide qué mes es.
- `src/simulacion/` implementa la API con datos de ejemplo (el local de repuestos de la landing, de junio a diciembre de 2026). Calcula en centavos con `BigInt` y aplica RN-12 a RN-15, RN-19, RN-21, RN-22 y RN-28. Responde los mismos errores que el diseño del sistema (sección 4) y la [guía de permisos por plan](../guias/permisos-por-plan.md): cuerpo fuera del contrato (400), cuenta vencida en solo lectura en todo lo que no es `GET`, incluida la vista previa (402), función que el plan no incluye (402), rol o sucursal ajena (403), stock (409) y reglas de negocio (422). Un error propio de la simulación sale como 500, nunca como "sin conexión". `VITE_SIMULAR=no` usa la API real.
- **Entrada simulada**: mientras no esté Auth0 (ADR-0010), una pantalla permite elegir con qué persona entrar y el estado del plan. El marco tiene un panel para cambiarlos sin salir. Con la API real, `SesionProvider` muestra que falta conectar Auth0 hasta que se configure.
- **Comprobante** (RN-18): la página arma el comprobante en A4 o en ticket de 80 mm y lo imprime con el diálogo del navegador, que también lo guarda en PDF. No se suma una librería de PDF. El alto del ticket se mide para que el rollo se corte después de la leyenda.
- **Dos builds**: `npm run build` es la SPA para Amplify, con rutas normales. `npm run build:vista` usa rutas relativas y rutas con `#` para alojarla donde no hay reescritura a `index.html`. En ese build el comprobante avisa que no se puede imprimir, porque el frame de la vista previa ignora `window.print`.

### Consecuencias

- 👍 Al llegar la API, se borra `src/simulacion/` y se cambia una variable: los componentes no cambian.
- 👍 El contrato se prueba con pantallas reales antes de escribir Go. Ya hubo cambios por eso: el importe por línea, separado del descuento por medio de pago, y los códigos 402 y 403 alineados con la guía de permisos.
- 👍 `npm run verificar` recorre la app en Chromium con cada rol y estado del plan, en escritorio y en celular.
- 👎 La simulación repite reglas que después va a implementar el backend. Las dos pueden divergir: el contrato y los requisitos mandan.
- 👎 La simulación vive en memoria: lo vendido se pierde al recargar.
- 👎 El comprobante depende del diálogo de impresión de cada navegador. Si hace falta un PDF idéntico en todos, se revisa.

## Más información

- [Requisitos del MVP](../requisitos/mvp.md): CU-12, CU-16, CU-18, RN-12 a RN-15, RN-18, RN-19, RN-21, RN-22, RN-27, RN-28.
- [openapi-fetch](https://openapi-ts.dev/openapi-fetch/), opción `fetch` de `createClient`.
- [Guía de la app web](../guias/app-web.md): cómo correrla, qué hace cada pantalla, las cifras esperadas y las limitaciones.
- [Notas de la API](../guias/api-contrato.md): el contrato de esta entrega, los errores y las preguntas abiertas.
- `client/README.md`: los comandos.
