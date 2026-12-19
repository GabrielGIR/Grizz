# Grizz · landing

Página pública de Grizz en React + Vite, prerenderizada a HTML estático ([ADR-0019](../docs/adr/0019-landing-react-vite.md), [ADR-0020](../docs/adr/0020-prerender-landing.md)).

```bash
npm install
npm run dev      # desarrollo en http://localhost:5173
npm run build    # typecheck, build del cliente, build SSR y prerender a dist/index.html
npm run preview  # sirve dist/ en http://localhost:4173
npm run lint     # oxlint
```
