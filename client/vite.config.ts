import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import csp from './csp.json' with { type: 'json' }

// The app (SPA) at app.dominio, served by Amplify with every route rewritten to index.html (ADR-0011).
// While developing, the API runs on this machine (docs/guias/desarrollo-local.md) and Vite passes its requests on,
// so the browser sees a single origin and there is no CORS to configure.
const API = process.env.API_LOCAL ?? 'http://localhost:8080'
const proxy = { '/v1': API, '/local': API }

// What the browser lets the page do. infra/prod/app.tf sends the same rules in production, with the real addresses in
// place of API and AUTH0; the preview sends them too, so pruebas/verificar.mjs catches anything they would break.
const auth0 = process.env.VITE_AUTH0_DOMAIN ? 'https://' + process.env.VITE_AUTH0_DOMAIN : ''
const politica = Object.entries(csp)
  .map(([regla, valor]) => `${regla} ${valor.replace(/\bAPI\b/, '').replace(/\bAUTH0\b/, auth0).trim() || "'none'"}`)
  .join('; ')

export default defineConfig({
  plugins: [react()],
  server: { port: 5174, proxy },
  preview: { proxy, headers: { 'Content-Security-Policy': politica } },
})
