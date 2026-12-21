import { renderToString } from 'react-dom/server'
import { Root } from './Root.tsx'
import type { Pagina } from './Root.tsx'

export function render(pagina: Pagina) {
  return renderToString(<Root pagina={pagina} />)
}
