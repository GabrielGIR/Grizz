import { useScroll } from 'motion/react'
import { useRef } from 'react'
import type { ReactNode } from 'react'
import { BearTrail } from './components/BearTrail'
import { Chapters } from './components/Chapters'
import { AumentoPrecios, EnDolares, StockBajo } from './components/Demos'
import { FaqIndex } from './components/FaqIndex'
import { PricingTable } from './components/PricingTable'
import { Forest } from './components/Forest'
import { Nav, Pie } from './components/Marco'
import { ProfitCard } from './components/ProfitCard'
import { Reveal } from './components/Reveal'
import { Trailer } from './components/Trailer'
import { useTema } from './theme'

// Habitat, never the bear: both are drawn in Forest.tsx, ice for the polar bear in light, pines for the black bear in dark.

function Hero() {
  const ref = useRef<HTMLElement>(null)
  const { scrollYProgress } = useScroll({ target: ref, offset: ['start start', 'end start'] })
  return (
    <section ref={ref} className="hero photo-block" aria-labelledby="titulo">
      <div className="photo">
        <Forest name="hero" progress={scrollYProgress} />
      </div>
      <Reveal className="hero-title">
        <h1 id="titulo" className="xl">
          <span>Cuánto ganás,</span> <span>de verdad.</span>
        </h1>
      </Reveal>
      <Reveal className="hero-copy" delay={0.08}>
        <p className="lead">
          Cargás stock, compras, ventas y gastos. Grizz te muestra la ganancia del mes, el margen de cada producto y cuánto se
          comió la inflación.
        </p>
        <div className="actions">
          <button type="button" className="btn">
            Probá 30 días gratis
          </button>
          <a className="link" href="#precios">
            Ver precios
          </a>
        </div>
        <p className="note">Con todo lo de Pro y sin tarjeta. Después, planes desde US$6 por mes.</p>
      </Reveal>
      <Reveal className="hero-card" delay={0.16}>
        <ProfitCard />
      </Reveal>
    </section>
  )
}

function ComoFunciona() {
  return (
    <section id="como-funciona" className="section" aria-labelledby="como-t">
      <div className="grid12 how-head">
        <Reveal className="how-title">
          <h2 id="como-t">Vos cargás, Grizz cuenta.</h2>
        </Reveal>
        <Reveal className="how-lead" delay={0.08}>
          <p className="lead">
            Tres cosas que ya hacés en tu negocio, y lo que Grizz te devuelve de cada una. El ejemplo es un local de repuestos de
            moto en noviembre.
          </p>
        </Reveal>
      </div>
      <Chapters />
    </section>
  )
}

function Preguntas() {
  return (
    <section id="preguntas" className="section" aria-labelledby="preguntas-t">
      <Reveal>
        <h2 id="preguntas-t" className="faq-title">
          Preguntas frecuentes
        </h2>
      </Reveal>
      <Reveal delay={0.08}>
        <FaqIndex />
      </Reveal>
    </section>
  )
}

// Three Pro tools, each seen through a window onto the app.
const EXTRAS: [string, string, ReactNode][] = [
  ['Aumentos', 'Subís un porcentaje a una categoría y ves cada precio nuevo. Nada cambia hasta que confirmás.', <AumentoPrecios />],
  ['Stock bajo', 'Le ponés un mínimo a cada producto y Grizz te lista los que quedaron por debajo.', <StockBajo />],
  ['En dólares', 'Cada venta se convierte al oficial y al blue de su día, y la ganancia del mes también.', <EnDolares />],
]

function Cierre() {
  return (
    <section className="section closing" aria-labelledby="cierre-t">
      <Reveal className="closing-head">
        <h2 id="cierre-t">Que la inflación no te gane.</h2>
        <p className="lead">
          Revisás cada aumento antes de aplicarlo, sabés qué reponer a tiempo y ves tu ganancia en dólares. Todo viene con Pro:
          probalo 30 días gratis y sin tarjeta.
        </p>
        <div className="actions">
          <button type="button" className="btn">
            Probá 30 días gratis
          </button>
          <button type="button" className="link">
            Ingresar
          </button>
        </div>
      </Reveal>
      <ul className="closing-list">
        {EXTRAS.map(([titulo, texto, demo], i) => (
          <li key={titulo}>
            <Reveal delay={0.08 * i}>
              <div className="closing-frame">{demo}</div>
              <h3>{titulo}</h3>
              <p>{texto}</p>
            </Reveal>
          </li>
        ))}
      </ul>
    </section>
  )
}

export default function App() {
  const [tema, elegir] = useTema()
  return (
    <>
      <a className="skip" href="#contenido">
        Saltar al contenido
      </a>
      <div id="arriba" />
      <Nav inicio="" tema={tema} elegir={elegir} />
      <main id="contenido">
        <Hero />
        <BearTrail />
        <ComoFunciona />
        <Trailer />
        <PricingTable />
        <Preguntas />
        <Cierre />
      </main>
      <Pie inicio="" />
    </>
  )
}
