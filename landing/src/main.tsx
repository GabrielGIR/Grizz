import { createRoot, hydrateRoot } from 'react-dom/client'
import './styles.css'
import { Root } from './Root.tsx'

const container = document.getElementById('root')!
const pagina = container.dataset.pagina === 'privacidad' ? 'privacidad' : 'inicio'
// The build prerenders each page into #root; the dev server serves it empty.
if (container.hasChildNodes()) hydrateRoot(container, <Root pagina={pagina} />)
else createRoot(container).render(<Root pagina={pagina} />)
