import { useEffect, useId, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'

const ITEMS = [
  { question: '¿Grizz factura?', answer: 'No. Grizz no reemplaza tu facturador: te dice cuánto ganás. Seguís facturando como siempre, y el comprobante de Grizz dice «Documento no válido como factura».' },
  { question: '¿Qué pasa cuando termina la prueba?', answer: 'La cuenta queda en solo lectura: ves tus números y exportás tus datos, pero no cargás ventas nuevas hasta elegir un plan.' },
  { question: '¿Cómo pago?', answer: 'En pesos, al dólar oficial del día, por transferencia o con un link de Mercado Pago. No hay débito automático.' },
  { question: '¿De dónde sale la inflación?', answer: 'Del IPC nacional del INDEC. Los meses anteriores se pasan a pesos del último mes publicado, y si el índice del mes no salió, figura como pendiente.' },
  { question: '¿Mis empleados ven los costos?', answer: 'No. Encargados y empleados venden y ven el stock y los precios de su sucursal. Los costos, los márgenes y la ganancia los ve solo el dueño.' },
  { question: '¿Cómo sumo a mi equipo?', answer: 'Generás un link con el rol y la sucursal. Vale siete días y sirve una sola vez. El dueño no cuenta en el límite de usuarios del plan.' },
  { question: '¿Puedo llevarme mis datos?', answer: 'Sí, cuando quieras: exportás todo en CSV, en cualquier plan y aunque la cuenta esté vencida.' },
  { question: '¿Y si me doy de baja?', answer: 'La cuenta queda en solo lectura y se borra a los 30 días. Si te arrepentís antes, la recuperás como estaba.' },
]

/** Questions on the left, one large answer on the right; an accordion when narrow. */
export function FaqIndex() {
  const [selected, setSelected] = useState(0)
  const [wide, setWide] = useState(true)
  // Until hydration every answer is open, so the page reads in full without JavaScript.
  const [hydrated, setHydrated] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const buttons = useRef<(HTMLButtonElement | null)[]>([])
  const id = useId()

  useEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => setWide(el.clientWidth >= 760)
    measure()
    setHydrated(true)
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const move = (e: KeyboardEvent, i: number) => {
    const keys: Record<string, number> = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: ITEMS.length - 1 }
    const next = keys[e.key] ?? -1
    if (next < 0 || next >= ITEMS.length) return
    e.preventDefault()
    buttons.current[next]?.focus()
  }

  if (!wide) {
    return (
      <div ref={ref} className="faq">
        {ITEMS.map((item, i) => {
          const open = i === selected
          return (
            <div key={i}>
              <button type="button" className="faq-q" aria-expanded={open} aria-controls={id + '-a' + i} onClick={() => setSelected(open ? -1 : i)}>
                <span aria-hidden="true" className="dot" />
                <span>{item.question}</span>
              </button>
              <p id={id + '-a' + i} hidden={hydrated && !open} className="faq-a">
                {item.answer}
              </p>
            </div>
          )
        })}
      </div>
    )
  }

  // Closing the open question in the accordion leaves none selected: as tabs, the first one stands in.
  const current = Math.max(selected, 0)
  return (
    <div ref={ref} className="faq faq-wide">
      <div role="tablist" aria-orientation="vertical" aria-label="Preguntas">
        {ITEMS.map((item, i) => {
          const on = i === current
          return (
            <button
              key={i}
              ref={(el) => {
                buttons.current[i] = el
              }}
              type="button"
              role="tab"
              className="faq-q"
              id={id + '-q' + i}
              aria-selected={on}
              aria-controls={id + '-pane'}
              tabIndex={on ? 0 : -1}
              onClick={() => setSelected(i)}
              onMouseEnter={() => setSelected(i)}
              onFocus={() => setSelected(i)}
              onKeyDown={(e) => move(e, i)}
            >
              <span aria-hidden="true" className="dot" />
              <span>{item.question}</span>
            </button>
          )
        })}
      </div>
      <div id={id + '-pane'} role="tabpanel" aria-labelledby={id + '-q' + current} className="faq-pane" tabIndex={0}>
        {/* Every answer is in the HTML, and shown until hydration, for search engines and for no JavaScript; the shown one fades in from CSS. */}
        {ITEMS.map((item, i) => (
          <p key={i} hidden={hydrated && i !== current}>
            {item.answer}
          </p>
        ))}
      </div>
    </div>
  )
}
