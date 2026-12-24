import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
// Two HTML pages, each prerendered by scripts/prerender.mjs: the landing and the privacy policy.
export default defineConfig({
  plugins: [react()],
  build: {
    rolldownOptions: {
      input: {
        inicio: 'index.html',
        privacidad: 'privacidad/index.html',
      },
    },
  },
})
