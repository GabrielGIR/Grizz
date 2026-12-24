---
status: aceptada
date: 2026-12-21
---

# Landing con más de una página prerenderizada, y fuentes servidas por el sitio

> Se escribió como ADR-0023 en `main`. Al juntar las ramas pasó a ser el 0034, porque ese número ya lo tenía [otro](0023-estado-suscripcion-y-solo-lectura.md).

Modifica [ADR-0019](0019-landing-react-vite.md), en su consecuencia sobre las fuentes, y [ADR-0020](0020-prerender-landing.md), que prerenderizaba una sola página.

## Contexto y planteo del problema

Antes de lanzar, la landing necesita una política de privacidad (Ley 25.326, [requisitos](../requisitos/mvp.md#7-pendientes-fuera-del-código)). Es una página aparte, con su propia dirección, y tiene que llegar en el HTML como la landing. Además, las fuentes se pedían a Fontshare en cada visita: un pedido a un tercero que no hace falta y que deja la página sin sus fuentes si ese servicio falla.

## Factores de decisión

- La política tiene que leerse sin JavaScript y tener una dirección propia (`/privacidad/`).
- Encabezado y pie iguales en todas las páginas, sin duplicar código.
- No sumar dependencias ni un router para dos páginas.
- La licencia de las fuentes tiene que permitir servirlas desde el sitio.

## Opciones consideradas

1. **Varias entradas HTML de Vite y el mismo prerender:** cada página tiene su `index.html`, y `#root` indica cuál es (`data-pagina`).
2. **Un router en el cliente** (React Router). Una sola entrada HTML; para prerenderizar cada ruta hace falta lo mismo que en la opción 1, más una dependencia.
3. **Un plugin de SSG** (vite-ssg, vike). Ya se descartó en ADR-0020 por ser una dependencia para muy poco.

## Decisión

Opción 1, y las fuentes pasan a `landing/public/fuentes`.

- `vite.config.ts` declara las entradas `index.html` y `privacidad/index.html`.
- `Root` recibe la página; `main.tsx` la lee de `#root[data-pagina]`, y `entry-server.tsx` la recibe del script de prerender. Así el servidor y el navegador dibujan siempre la misma.
- `scripts/prerender.mjs` recorre las páginas y falla si a alguna le faltan sus textos clave.
- Encabezado y pie viven en `src/components/Marco.tsx`. En la landing los enlaces son anclas (`#precios`); en las otras páginas llevan a la landing (`/#precios`). El pie enlaza a la política.
- Fuentes: Switzer (400, 500) y Cabinet Grotesk (500) en woff2, los mismos archivos que servía Fontshare. Las declara `styles.css`, y cada página precarga las dos que usa la primera pantalla. La ITF Free Font License permite el uso comercial y pide nombrar las fuentes y acreditar a ITF; el crédito está en `styles.css` y en `landing/README.md`.

### Consecuencias

- Una página nueva necesita su HTML de entrada, su entrada en `vite.config.ts`, su caso en `Root` y en `prerender.mjs`.
- Los dos HTML de entrada repiten el `<head>` (precarga de fuentes y el script del tema). Un cambio ahí se hace en los dos.
- La política tiene marcadores `{{...}}` para los datos del responsable, que no están en el repo. La página los muestra como espacios a completar, y el build los lista como pendientes en cada corrida. Hay que completarlos antes de lanzar.
- El hosting tiene que servir `privacidad/index.html` en `/privacidad/`. Amplify y cualquier hosting estático lo hacen sin configuración.
- Sin pedidos a Fontshare: la página ya no depende de un tercero para dibujarse.
