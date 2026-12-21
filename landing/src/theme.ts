import { useCallback, useLayoutEffect, useState } from 'react'

// Light is the polar bear, dark is the black bear. index.html sets <html data-tema> before paint,
// and the CSS draws the scene and the pressed theme button from that attribute, so the prerendered page is right from the start.
export type Tema = 'claro' | 'oscuro'

export function useTema() {
  // The server cannot know the theme: start where it did, then read the real one before paint.
  const [tema, setTema] = useState<Tema>('claro')
  useLayoutEffect(() => {
    setTema(document.documentElement.dataset.tema === 'oscuro' ? 'oscuro' : 'claro')
  }, [])
  const elegir = useCallback((t: Tema) => {
    try {
      localStorage.setItem('grizz-tema', t)
    } catch {
      // Private mode: the choice lasts until reload.
    }
    setTema(t)
    const aplicar = () => {
      document.documentElement.dataset.tema = t
    }
    // The page cross-fades between themes (styles.css, ::view-transition). Motion's animateView wraps this same browser API;
    // for one whole-page swap the native call is enough. Without support, or with reduced motion, the swap is instant.
    if (!document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) aplicar()
    else document.startViewTransition(aplicar)
  }, [])
  return [tema, elegir] as const
}

/** False on the server and with reduced motion: scroll-driven pieces then show their finished state. Read before paint. */
export function useLive() {
  const [live, setLive] = useState(false)
  useLayoutEffect(() => {
    const query = matchMedia('(prefers-reduced-motion: no-preference)')
    const update = () => setLive(query.matches)
    update()
    query.addEventListener('change', update)
    return () => query.removeEventListener('change', update)
  }, [])
  return live
}
