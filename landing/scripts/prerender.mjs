// Renders each page once at build time and writes it into its HTML file, so the HTML carries the content.
import { readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const server = root + 'dist-server/entry-server.js'
const { render } = await import(pathToFileURL(server).href)

// For each page, the words a search engine must find; if one is missing, the prerender is broken.
const PAGINAS = [
  {
    pagina: 'inicio',
    archivo: 'dist/index.html',
    palabras: ['Cuánto ganás', 'Vos cargás, Grizz cuenta.', 'Sin letra chica', 'Precios', 'Preguntas frecuentes', 'Documento no válido como factura', 'se borra a los 30 días', 'Privacidad'],
  },
  {
    pagina: 'privacidad',
    archivo: 'dist/privacidad/index.html',
    palabras: ['Política de privacidad', '25.326', 'Agencia de Acceso a la Información Pública'],
  },
]

for (const { pagina, archivo, palabras } of PAGINAS) {
  const file = root + archivo
  const html = await readFile(file, 'utf8')
  const slot = `<div id="root" data-pagina="${pagina}"></div>`
  if (!html.includes(slot)) throw new Error(`${archivo} has no empty ${slot} to fill`)
  const body = render(pagina)
  for (const words of palabras) {
    if (!body.includes(words)) throw new Error(`prerender of ${archivo} is missing: ${words}`)
  }
  await writeFile(file, html.replace(slot, `<div id="root" data-pagina="${pagina}">${body}</div>`))
  console.log(`prerendered ${archivo} (${Math.round(body.length / 1024)} kB of HTML)`)
  // Data the owner still has to fill in (src/privacidad.ts): allowed while building, not for a launch.
  const pendientes = [...new Set(body.match(/data-pendiente="[^"]+"/g) ?? [])]
  if (pendientes.length) console.warn(`  pending before launch: ${pendientes.map((p) => p.slice(16, -1)).join(', ')}`)
}

await rm(root + 'dist-server', { recursive: true, force: true })
