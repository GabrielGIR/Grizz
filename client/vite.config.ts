import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The app (SPA) at app.dominio, served by Amplify with every route rewritten to index.html (ADR-0011).
// While developing, the API runs on this machine (docs/guias/desarrollo-local.md) and Vite passes its requests on,
// so the browser sees a single origin and there is no CORS to configure.
const API = process.env.API_LOCAL ?? 'http://localhost:8080'
const proxy = { '/v1': API, '/local': API }

export default defineConfig({
  plugins: [react()],
  server: { port: 5174, proxy },
  preview: { proxy },
})
