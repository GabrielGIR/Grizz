---
status: modificada por ADR-0020 y ADR-0023
date: 2026-12-15
---

# Landing en React + Vite dentro del repo, no en Framer

## Contexto y planteo del problema

La primera versión de la landing se armó en Framer, a través de su conector. Tenía dos problemas:

- Los chequeos de diseño (el inspector y el lint de taste-skill, el detector de impeccable) necesitan la página servida. En Framer eso obliga a publicarla, y no se quería publicar todavía.
- Los componentes propios (las pantallas de ejemplo, la tarjeta de ganancia, el rastro de huellas, las preguntas) ya eran React con Motion. Vivían en Framer, fuera del repo.

## Factores de decisión

- Poder revisar la página en local, sin publicarla.
- Tener el código en el repo, junto a la documentación y, más adelante, a la app.
- La app va a ser React (diseño del sistema), así que colores, tipografías y componentes se pueden compartir.
- Animaciones de scroll (capítulos fijos, contadores) sin depender de lo que permite el editor.

## Opciones consideradas

1. **Seguir en Framer.** Edición visual de textos y hosting incluido, pero los chequeos solo corren publicando y el código queda fuera del repo.
2. **React + Vite en `landing/`.** Chequeos en local, código en el repo, mismo stack que la app. Se pierde la edición visual.
3. **HTML y CSS sin framework.** Más liviano, pero habría que reescribir en otro formato los componentes que ya eran React.

## Decisión

Opción 2: la landing es un proyecto React + Vite + TypeScript en `landing/`, con Motion para las animaciones. Framer queda como referencia y no se mantiene.

### Consecuencias

- `npm run build` genera `landing/dist`, estático. El hosting no está decidido; lo natural es servirla junto al front en Amplify ([ADR-0011](0011-deploy-lambda-amplify.md)).
- La página se dibuja con JavaScript. Para buscadores conviene prerenderizarla antes de lanzar (pendiente).
- Las fuentes (Switzer y Cabinet Grotesk) se cargan desde Fontshare. Alojarlas en el sitio queda pendiente.
- Los textos se cambian en el código, no en un editor visual.

## Más información

- Notas de diseño y críticas: `.taste-skill/notes.md`.
- Contexto de producto para el diseño: `PRODUCT.md`.
