import { renderToString } from 'react-dom/server'
import { Root } from './Root.tsx'

export function render() {
  return renderToString(<Root />)
}
