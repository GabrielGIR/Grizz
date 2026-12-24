import { useEffect, useRef } from 'react'

// A barcode scanner is a keyboard: it types the code and Enter wherever the focus is, which after a click may be a
// button or nothing at all. These two keep a scan from getting lost.

const escribeEn = (e: Element | null) => !!e?.closest('input:not([type=checkbox], [type=radio]), select, textarea')
const suelta = (e: KeyboardEvent) => !e.ctrlKey && !e.metaKey && !e.altKey && !escribeEn(document.activeElement) && !document.querySelector('dialog[open]')
const esTexto = (e: KeyboardEvent) => e.key.length === 1 && e.key !== ' '

/** What is typed outside any field goes to this one: focusing it on the way down makes that same key land in it. */
export function useTecladoVaA(campo: { current: HTMLElement | null }) {
  useEffect(() => {
    const tecla = (e: KeyboardEvent) => {
      if (suelta(e) && esTexto(e)) campo.current?.focus()
    }
    document.addEventListener('keydown', tecla)
    return () => document.removeEventListener('keydown', tecla)
  }, [campo])
}

/** A whole scan (a code and Enter, in one go) where there is no field to take it. A stray key does nothing. */
export function useEscaneo(hacer: (codigo: string) => void) {
  const alLeer = useRef(hacer)
  useEffect(() => {
    alLeer.current = hacer
  })
  useEffect(() => {
    let codigo = ''
    let ultima = 0
    const tecla = (e: KeyboardEvent) => {
      if (!suelta(e)) return
      if (e.timeStamp - ultima > 500) codigo = ''
      ultima = e.timeStamp
      if (esTexto(e)) codigo += e.key
      else if (e.key === 'Enter' && codigo.length >= 3) {
        // Otherwise it would also press the button that has the focus.
        e.preventDefault()
        alLeer.current(codigo)
        codigo = ''
      }
    }
    document.addEventListener('keydown', tecla)
    return () => document.removeEventListener('keydown', tecla)
  }, [])
}

/** Back to the search, ready for the next scan. Not on a phone, where the focus opens the keyboard over the ticket. */
export function volverA(campo: { current: HTMLElement | null }) {
  if (window.matchMedia('(pointer: fine)').matches) campo.current?.focus()
}
