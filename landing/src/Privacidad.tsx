import { Fragment } from 'react'
import { Nav, Pie } from './components/Marco'
import { useTema } from './theme'
import { INTRO, PENDIENTES, SECCIONES, VIGENCIA } from './privacidad'

// The privacy policy: a quiet page of text with the landing's frame. The words live in privacidad.ts.

const MARCA = /(\{\{[A-Z0-9_]+\}\}|[\w.+-]+@[\w-]+(?:\.[\w-]+)+)/

/** Data the owner still has to provide shows as a marked blank; an email address becomes a link. */
function Texto({ texto }: { texto: string }) {
  return texto.split(MARCA).map((parte, i) => {
    const clave = parte.match(/^\{\{([A-Z0-9_]+)\}\}$/)?.[1]
    if (clave)
      return (
        <span key={i} className="pendiente" data-pendiente={clave}>
          {PENDIENTES[clave] ?? clave}
        </span>
      )
    if (i % 2 === 1) return <a key={i} href={'mailto:' + parte}>{parte}</a>
    return <Fragment key={i}>{parte}</Fragment>
  })
}

export function Privacidad() {
  const [tema, elegir] = useTema()
  return (
    <>
      <a className="skip" href="#contenido">
        Saltar al contenido
      </a>
      <Nav inicio="/" tema={tema} elegir={elegir} />
      <main id="contenido" className="legal">
        <header className="legal-head">
          <h1>Política de privacidad</h1>
          <p className="lead">{INTRO}</p>
          <p className="note">
            <Texto texto={VIGENCIA} />
          </p>
        </header>
        <div className="legal-body">
          <nav aria-label="En esta página" className="legal-index">
            <ol>
              {SECCIONES.map((s) => (
                <li key={s.id}>
                  <a href={'#' + s.id}>{s.titulo}</a>
                </li>
              ))}
            </ol>
          </nav>
          <div className="legal-text">
            {SECCIONES.map((s) => (
              <section key={s.id} id={s.id} aria-labelledby={s.id + '-t'}>
                <h2 id={s.id + '-t'}>{s.titulo}</h2>
                {s.parrafos.map((p, i) => (
                  <p key={i}>
                    <Texto texto={p} />
                  </p>
                ))}
              </section>
            ))}
          </div>
        </div>
      </main>
      <Pie inicio="/" />
    </>
  )
}
