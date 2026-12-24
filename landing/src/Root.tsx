import { StrictMode } from 'react'
import { MotionConfig } from 'motion/react'
import App from './App.tsx'
import { Privacidad } from './Privacidad.tsx'

export type Pagina = 'inicio' | 'privacidad'

// The same tree for the prerender (entry-server.tsx) and the browser (main.tsx).
// Which page it is comes from the HTML file itself (#root's data-pagina), so both sides always agree.
export function Root({ pagina }: { pagina: Pagina }) {
  return (
    <StrictMode>
      <MotionConfig reducedMotion="user">{pagina === 'privacidad' ? <Privacidad /> : <App />}</MotionConfig>
    </StrictMode>
  )
}
