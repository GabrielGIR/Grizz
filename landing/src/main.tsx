import { createRoot, hydrateRoot } from 'react-dom/client'
import './styles.css'
import { Root } from './Root.tsx'

const container = document.getElementById('root')!
// The build prerenders the page into #root; the dev server serves it empty.
if (container.hasChildNodes()) hydrateRoot(container, <Root />)
else createRoot(container).render(<Root />)
