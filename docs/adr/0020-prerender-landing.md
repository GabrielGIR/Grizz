---
status: modificada por ADR-0021 y ADR-0034
date: 2026-12-15
---

# Prerender de la landing en el build

Modifica [ADR-0019](0019-landing-react-vite.md) en su consecuencia sobre buscadores.

## Contexto y planteo del problema

La landing en React + Vite servía un `<div id="root">` vacío y se dibujaba con JavaScript. Un buscador o un visitante sin JavaScript no veía nada. Las respuestas de las preguntas frecuentes, además, existían solo de a una.

## Factores de decisión

- El HTML tiene que traer todo el texto: titular, secciones, precios y las ocho respuestas.
- Nada se puede ocultar a la espera de JavaScript: ni el titular ni las entradas animadas.
- El tema (claro u oscuro) se conoce en el navegador, no al hacer el build.
- No sumar dependencias ni un servidor.

## Opciones consideradas

1. **Prerender propio en el build:** `renderToString` de React y un script que vuelca el resultado en `dist/index.html`.
2. **Un plugin de SSG (vite-ssg, vike).** Resuelve rutas y datos, pero es una dependencia para una sola página.
3. **Pasar a un framework con SSR (Next, Astro).** Es otra migración, desproporcionada para este problema.

## Decisión

Opción 1. `npm run build` hace el build del cliente, un build SSR de `src/entry-server.tsx` y corre `scripts/prerender.mjs`. Ese script falla si al HTML le falta alguno de los textos clave. En el navegador, `main.tsx` hidrata lo prerenderizado; en desarrollo, como `#root` llega vacío, dibuja de cero.

### Consecuencias

- Lo que depende del navegador (tema, medidas, `localStorage`) va en efectos, no en el render. Si no, la hidratación no coincide con el HTML.
- **Animaciones:** el HTML llega visible. Al hidratar, solo lo que está debajo de la pantalla se oculta para entrar animado, y las cifras vuelven a 0 para contar.
- **Tema:** el botón pulsado se dibuja con CSS a partir de `<html data-tema>`, que el script del `<head>` pone antes de pintar.
- **Fotos de cada tema:** van en un `<picture>` con una `<source>` para el oscuro, así cada visitante baja solo la foto de su tema. Excepción: si eligió un tema distinto al de su sistema, el hero baja las dos fotos.
- **Preguntas frecuentes:** las ocho respuestas están en el HTML; las que no están elegidas llevan `hidden`.

## Más información

- Verificación del 15/12/2026, con Edge headless sobre el build:
  - Sin errores de hidratación.
  - Una sola foto por tema cuando no hay elección guardada.
  - Contenido visible sin JavaScript.
