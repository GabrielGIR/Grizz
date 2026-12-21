import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The app (SPA) at app.dominio, served by Amplify with every route rewritten to index.html (ADR-0011).
// `--mode vista` builds a self-contained preview: relative paths and hash routes, for hosts without that rewrite.
export default defineConfig(({ mode }) => ({
  plugins: [react()],
  base: mode === 'vista' ? './' : '/',
  server: { port: 5174 },
}))
