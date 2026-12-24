import { motion, useScroll, useTransform } from 'motion/react'
import { useRef } from 'react'
import { useLive } from '../theme'
import type { Tema } from '../theme'

// The frame every page shares: the navigation and the footer.
// On the home page the links are anchors; on any other page they lead back to the home page's sections.

// shortcut: the sign-up and log-in buttons have no destination yet; make them links when the app has its URLs.

const SECCIONES = [
  ['Cómo funciona', '#como-funciona'],
  ['Precios', '#precios'],
  ['Preguntas', '#preguntas'],
] as const

export const PRIVACIDAD = '/privacidad/'

/** `inicio` is the home page's path as seen from the current page: '' on the home page itself, '/' anywhere else. */
type Props = { inicio: '' | '/' }

export function Nav({ inicio, tema, elegir }: Props & { tema: Tema; elegir: (t: Tema) => void }) {
  return (
    <header className="nav">
      <a className="wordmark" href={inicio || '#arriba'}>
        Grizz
      </a>
      <nav aria-label="Secciones" className="nav-links">
        {SECCIONES.map(([texto, href]) => (
          <a key={href} href={inicio + href}>
            {texto}
          </a>
        ))}
      </nav>
      <div className="nav-end">
        <div role="group" aria-label="Tema" className="seg seg-tema">
          <button type="button" data-value="claro" aria-pressed={tema === 'claro'} onClick={() => elegir('claro')}>
            Claro
          </button>
          <button type="button" data-value="oscuro" aria-pressed={tema === 'oscuro'} onClick={() => elegir('oscuro')}>
            Oscuro
          </button>
        </div>
        <button type="button" className="link-plain nav-login">
          Ingresar
        </button>
        <button type="button" className="btn btn-sm nav-cta">
          Probá gratis
        </button>
      </div>
    </header>
  )
}

// The footer lies under the page: as the page scrolls off it, it fades in and the name rises out of the bottom edge.
// Its content is held still against the screen while the footer's own box rises, so it reads as uncovered, not scrolled in.
export function Pie({ inicio }: Props) {
  const ref = useRef<HTMLElement>(null)
  const live = useLive()
  const { scrollYProgress } = useScroll({ target: ref, offset: ['start end', 'end end'] })
  const y = useTransform(scrollYProgress, [0, 1], ['-100%', '0%'])
  const opacity = useTransform(scrollYProgress, [0, 0.8], [0, 1])
  const rise = useTransform(scrollYProgress, [0.3, 1], ['70%', '0%'])
  return (
    <footer
      ref={ref}
      className="footer"
      // A link reached by keyboard while the page still covers it: finish uncovering, or its focus would be hidden.
      onFocus={(e) => {
        if (e.target.matches(':focus-visible')) window.scrollTo({ top: document.documentElement.scrollHeight })
      }}
    >
      <motion.div className="footer-in" style={live ? { y, opacity } : undefined}>
        <div className="footer-line">
          <p>Grizz · ganancia real para comercios</p>
          <nav aria-label="Secciones del pie">
            {SECCIONES.map(([texto, href]) => (
              <a key={href} href={inicio + href}>
                {texto}
              </a>
            ))}
            <a href={PRIVACIDAD}>Privacidad</a>
          </nav>
          <p className="footer-end">© 2026</p>
        </div>
        <motion.p className="footer-mark" aria-hidden="true" style={live ? { y: rise } : undefined}>
          Grizz
        </motion.p>
      </motion.div>
    </footer>
  )
}
