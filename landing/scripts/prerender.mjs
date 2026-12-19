// Renders the page once at build time and writes it into dist/index.html, so the HTML carries the content.
import { readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const page = root + 'dist/index.html'
const server = root + 'dist-server/entry-server.js'

const { render } = await import(pathToFileURL(server).href)
const html = await readFile(page, 'utf8')
const slot = '<div id="root"></div>'
if (!html.includes(slot)) throw new Error('dist/index.html has no empty #root to fill')

const body = render()
// The words a search engine must find; if one is missing, the prerender is broken.
for (const words of ['Cuánto ganás', 'Vos cargás, Grizz cuenta.', 'Sin letra chica', 'Precios', 'Preguntas frecuentes', 'Documento no válido como factura', 'se borra a los 30 días']) {
  if (!body.includes(words)) throw new Error('prerender is missing: ' + words)
}

await writeFile(page, html.replace(slot, `<div id="root">${body}</div>`))
await rm(root + 'dist-server', { recursive: true, force: true })
console.log(`prerendered dist/index.html (${Math.round(body.length / 1024)} kB of HTML)`)
