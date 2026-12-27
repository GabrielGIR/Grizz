import { useSyncExternalStore } from 'react'

// How this browser shows Grizz. Each choice lives in <html data-…>, set before the first paint (public/tema.js);
// whoever draws by it hears the change.

const oyentes = new Set<() => void>()
const escuchar = (f: () => void) => {
  oyentes.add(f)
  return () => void oyentes.delete(f)
}

/** One choice between two; the first is what there is when nothing was chosen. */
function eleccion<A extends string, B extends string>(nombre: string, a: A, b: B) {
  const leer = (): A | B => (document.documentElement.dataset[nombre] === b ? b : a)
  const elegir = (v: A | B) => {
    try {
      localStorage.setItem(`grizz-${nombre}`, v)
    } catch {
      // Private mode: lasts until reload.
    }
    document.documentElement.dataset[nombre] = v
    oyentes.forEach((f) => f())
  }
  return () => [useSyncExternalStore(escuchar, leer), elegir] as const
}

/** The same choice as the landing ('grizz-tema'): light is the polar bear, dark the grizzly. */
export const useTema = eleccion('tema', 'claro', 'oscuro')

/** With the bear and where it lives, or the numbers alone, in the grays. */
export const useVista = eleccion('vista', 'dibujos', 'simple')
