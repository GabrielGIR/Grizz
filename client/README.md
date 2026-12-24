# Grizz · app

La app que usan los comercios, en React + Vite + TypeScript. Habla con la API de [`api/`](../api/).

```bash
npm install
npm run dev              # http://localhost:5174, con la API en http://localhost:8080
npm run build            # tipos y build en dist/
npm run lint             # oxlint
npm run api              # regenera src/api/esquema.d.ts desde ../api/openapi.yaml
npm run verificar        # usa la app en Chromium con cada rol. Antes, npm run build
npm run verificar:auth0  # el ingreso, con un Auth0 simulado
```

- Hace falta la API andando, con el comercio de ejemplo cargado: [guía de desarrollo local](../docs/guias/desarrollo-local.md).
- Qué ve cada rol, cómo está armada, las variables y cómo agregar una pantalla: [guía de la app](../docs/guias/app-web.md).
- `npm run api` corre `openapi-typescript` con TypeScript 5 vía `npx`, porque esa herramienta todavía lo pide y el proyecto usa el 7.
- La primera vez que se corre `verificar` en una máquina: `npx playwright install chromium`.

## Fuentes

Las mismas que la landing (Switzer y Cabinet Grotesk, de ITF, licencia ITF Free Font License), en `public/fuentes`. Ver [`../landing/README.md`](../landing/README.md).
