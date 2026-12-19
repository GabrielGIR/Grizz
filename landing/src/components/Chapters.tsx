import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { ars } from '../format'
import { CierreMes, CompraForm, GANANCIA, GastoForm, StockResult, Ticket, VentaForm } from './Demos'
import { Figure } from './Figure'
import { Reveal } from './Reveal'

type Chapter = {
  id: string
  tab: string
  title: string
  figure: number
  caption: string
  call: ReactNode
  response: ReactNode
  fit: '' | 'is-narrow' | 'is-wide'
}

const CHAPTERS: Chapter[] = [
  {
    id: 'compras',
    tab: 'Comprás',
    title: 'Primero, cargás lo que comprás.',
    figure: 50800,
    caption: 'es el nuevo costo promedio del casco. Grizz lo recalcula con cada compra.',
    call: <CompraForm />,
    response: <StockResult />,
    fit: '',
  },
  {
    id: 'ventas',
    tab: 'Vendés',
    title: 'Después, vendés como siempre.',
    figure: 111600,
    caption: 'cobrados en una sola venta, parte en efectivo y parte con Mercado Pago.',
    call: <VentaForm />,
    response: <Ticket />,
    fit: 'is-narrow',
  },
  {
    id: 'cierre',
    tab: 'Cerrás el mes',
    title: 'A fin de mes, mirás cuánto ganaste.',
    figure: GANANCIA,
    caption: 'de ganancia en noviembre, ya descontados costos y gastos. Es el 12,7 % de lo vendido.',
    call: <GastoForm />,
    response: <CierreMes />,
    fit: 'is-wide',
  },
]

/** Three chapters that scroll past a fixed rail: the steps on top, the figure that matters in the corner. */
export function Chapters() {
  const [active, setActive] = useState(0)
  const refs = useRef<(HTMLElement | null)[]>([])

  useEffect(() => {
    const observer = new IntersectionObserver(
      (entries) => {
        for (const e of entries) if (e.isIntersecting) setActive(Number((e.target as HTMLElement).dataset.index))
      },
      { rootMargin: '-45% 0px -50% 0px' },
    )
    refs.current.forEach((el) => el && observer.observe(el))
    return () => observer.disconnect()
  }, [])

  const go = (i: number) => {
    const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
    refs.current[i]?.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'start' })
  }
  const current = CHAPTERS[active]

  return (
    <div className="chapters grid12">
      <div className="rail">
        <nav aria-label="Pasos" className="rail-tabs">
          {CHAPTERS.map((ch, i) => (
            <button key={ch.id} type="button" aria-current={i === active ? 'step' : undefined} onClick={() => go(i)}>
              <span aria-hidden="true" className="dot" />
              {ch.tab}
            </button>
          ))}
        </nav>
        <div>
          <Figure value={current.figure} format={ars} className="figure-l" />
          <AnimatePresence mode="wait" initial={false}>
            <motion.p key={current.id} className="figure-caption" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.2 }}>
              {current.caption}
            </motion.p>
          </AnimatePresence>
        </div>
      </div>
      <div className="chapter-list">
        {CHAPTERS.map((ch, i) => (
          <article
            key={ch.id}
            id={ch.id}
            data-index={i}
            ref={(el) => {
              refs.current[i] = el
            }}
            className="chapter"
            aria-labelledby={ch.id + '-t'}
          >
            <Reveal>
              <h3 id={ch.id + '-t'}>{ch.title}</h3>
            </Reveal>
            <div className="chapter-figure">
              <Figure value={ch.figure} format={ars} className="figure-l" />
              <p className="figure-caption">{ch.caption}</p>
            </div>
            <Reveal delay={0.08} className="demo-call">
              {ch.call}
            </Reveal>
            <Reveal delay={0.16} className={'demo-response ' + ch.fit}>
              {ch.response}
            </Reveal>
          </article>
        ))}
      </div>
    </div>
  )
}
