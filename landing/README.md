# Grizz · landing

Página pública de Grizz en React + Vite, prerenderizada a HTML estático ([ADR-0019](../docs/adr/0019-landing-react-vite.md), [ADR-0020](../docs/adr/0020-prerender-landing.md)).

```bash
npm install
npm run dev      # desarrollo en http://localhost:5173
npm run build    # typecheck, build del cliente, build SSR y prerender a dist/index.html
npm run preview  # sirve dist/ en http://localhost:4173
npm run lint     # oxlint
```

## Fuentes

Switzer (400 y 500) y Cabinet Grotesk (500), de Indian Type Foundry (ITF), en `public/fuentes`. Se bajaron de Fontshare el 21/12/2026 en woff2: son los mismos archivos que servía su CDN. Las declara `src/styles.css`; las dos páginas precargan las que usa la primera pantalla.

Licencia: ITF Free Font License, de uso comercial libre. Pide nombrar las fuentes y reconocer que ITF es dueña de las marcas y del copyright ([términos](https://fontshare.com/terms)).

## Páginas

- `/`: la landing (`index.html`, `src/App.tsx`).
- `/privacidad/`: la política de privacidad (`privacidad/index.html`, `src/Privacidad.tsx`; el texto está en `src/privacidad.ts`). Los datos del responsable que faltan van entre `{{...}}`: la página los muestra como espacios a completar y el build los lista como pendientes.
