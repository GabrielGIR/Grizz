import { useCallback, useLayoutEffect, useState } from 'react'

// The same choice as the landing ('grizz-tema'): light is the polar bear, dark the black bear.
export type Tema = 'claro' | 'oscuro'

export function useTema() {
  const [tema, setTema] = useState<Tema>(() => (document.documentElement.dataset.tema === 'oscuro' ? 'oscuro' : 'claro'))
  useLayoutEffect(() => {
    document.documentElement.dataset.tema = tema
  }, [tema])
  const elegir = useCallback((t: Tema) => {
    try {
      localStorage.setItem('grizz-tema', t)
    } catch {
      // Private mode: lasts until reload.
    }
    setTema(t)
  }, [])
  return [tema, elegir] as const
}
