import { useScroll, useTransform } from 'motion/react'
import { useRef } from 'react'
import { BearTrail } from './components/BearTrail'
import { Chapters } from './components/Chapters'
import { FaqIndex } from './components/FaqIndex'
import { PricingTable } from './components/PricingTable'
import { Forest } from './components/Forest'
import { ProfitCard } from './components/ProfitCard'
import { Reveal } from './components/Reveal'
import { Trailer } from './components/Trailer'
import { useTema } from './theme'
import type { Tema } from './theme'

// shortcut: the sign-up and log-in buttons have no destination yet; make them links when the app has its URLs.

const SECCIONES = [
  ['Cómo funciona', '#como-funciona'],
  ['Precios', '#precios'],
  ['Preguntas', '#preguntas'],
] as const

// Habitat, never the bear: both are drawn in Forest.tsx, ice for the polar bear in light, pines for the black bear in dark.

function Nav({ tema, elegir }: { tema: Tema; elegir: (t: Tema) => void }) {
  return (
    <header className="nav">
      <a className="wordmark" href="#arriba">
        Grizz
      </a>
      <nav aria-label="Secciones" className="nav-links">
        {SECCIONES.map(([texto, href]) => (
          <a key={href} href={href}>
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

function Cierre() {
  const ref = useRef<HTMLElement>(null)
  const { scrollYProgress } = useScroll({ target: ref, offset: ['start end', 'end start'] })
  const centred = useTransform(scrollYProgress, (p) => p - 0.5)
  return (
    <section ref={ref} className="closing photo-block" aria-labelledby="cierre-t">
      <div className="photo">
        <Forest name="cierre" progress={centred} />
      </div>
      <Reveal className="closing-title">
        <h2 id="cierre-t" className="xl">
          Empezá por este mes.
        </h2>
      </Reveal>
      <Reveal className="closing-copy" delay={0.08}>
        <p className="lead">
          Cargá las ventas de un mes y mirá cuánto ganaste de verdad. Son 30 días gratis, con todo lo de Pro y sin tarjeta.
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
    </section>
  )
}

function Pie() {
  return (
    <footer className="footer">
      <div className="footer-line">
        <p>Grizz · ganancia real para comercios</p>
        <nav aria-label="Secciones del pie">
          {SECCIONES.map(([texto, href]) => (
            <a key={href} href={href}>
              {texto}
            </a>
          ))}
        </nav>
        <p className="footer-end">
          © 2026
        </p>
      </div>
      <p className="footer-mark" aria-hidden="true">
        Grizz
      </p>
    </footer>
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
      <Nav tema={tema} elegir={elegir} />
      <main id="contenido">
        <Hero />
        <BearTrail />
        <ComoFunciona />
        <Trailer />
        <PricingTable />
        <Preguntas />
        <Cierre />
      </main>
      <Pie />
    </>
  )
}
