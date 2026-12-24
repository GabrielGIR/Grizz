import { cloneElement, useEffect, useId, useRef, useState } from 'react'
import type { FormEvent, ReactElement, ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { ErrorApi } from '../api/cliente'
import { mensaje } from './Estado'

// The pieces every form is made of.

/** A label over its field, and below it the help or the error, tied to the field as its description. */
export function Campo({ etiqueta, ayuda, error, children }: { etiqueta: string; ayuda?: ReactNode; error?: string | null; children: ReactElement<{ 'aria-describedby'?: string }> }) {
  const id = useId()
  const debajo = error || ayuda
  return (
    <div className="fila-campo">
      <label className="fila-campo">
        <span className="campo-etiqueta">{etiqueta}</span>
        {debajo ? cloneElement(children, { 'aria-describedby': id }) : children}
      </label>
      {debajo && (
        <span id={id} className={error ? 'error' : 'nota'}>
          {debajo}
        </span>
      )}
    </div>
  )
}

/** Something the person has to know before going on, or why the last attempt failed. Nothing when there is nothing to say. */
export function Aviso({ error, children }: { error?: unknown; children?: ReactNode }) {
  if (!error) return children ? <p className="recuadro">{children}</p> : null
  const lista = error instanceof ErrorApi ? error.lista : []
  return (
    <div role="alert">
      <p className="error">{mensaje(error)}</p>
      {lista.length > 0 && (
        <ul className="error-lista">
          {lista.map((x) => (
            <li key={x}>{x}</li>
          ))}
        </ul>
      )}
    </div>
  )
}

/**
 * A window over the page, with the browser's own <dialog>: it traps the focus and closes with Esc.
 * It hangs from the body, because it may open from inside a form and a form cannot hold another one:
 * the inner submit would reload the page. React still bubbles its events to the parent, so submit stops here.
 */
export function Dialogo({ titulo, cerrar, ancho, children }: { titulo: string; cerrar: () => void; ancho?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  const id = useId()
  useEffect(() => {
    const d = ref.current!
    const antes = document.activeElement as HTMLElement | null
    d.showModal()
    // The browser starts on the first thing that takes the focus, the button that closes: the first field serves better.
    d.querySelector<HTMLElement>('input:not([disabled]), select:not([disabled]), textarea:not([disabled])')?.focus()
    return () => {
      d.close()
      // Back to where it was opened from; if voiding or saving took that button away, to the page.
      if (antes?.isConnected && antes !== document.body) antes.focus()
      else document.getElementById('contenido')?.focus()
    }
  }, [])
  return createPortal(
    <dialog
      ref={ref}
      className="dialogo"
      data-ancho={ancho || undefined}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault()
        cerrar()
      }}
      onSubmit={(e) => e.stopPropagation()}
    >
      <header className="dialogo-cabeza">
        <h2 id={id}>{titulo}</h2>
        <button type="button" className="btn-icono" aria-label="Cerrar" onClick={cerrar}>
          ×
        </button>
      </header>
      {children}
    </dialog>,
    document.body,
  )
}

type Envio = { isPending: boolean; error: unknown }

/** The end of a form: what went wrong, the button that sends and the one that gives up. */
export function Acciones({ envio, texto, enviando = 'Guardando…', cancelar, listo = true }: { envio: Envio; texto: string; enviando?: string; cancelar?: () => void; listo?: boolean }) {
  return (
    <>
      <Aviso error={envio.error} />
      <div className="acciones">
        <button className="btn" disabled={envio.isPending || !listo}>
          {envio.isPending ? enviando : texto}
        </button>
        {cancelar && (
          <button type="button" className="btn btn-sec" onClick={cancelar}>
            Cancelar
          </button>
        )}
      </div>
    </>
  )
}

/** Voiding anything asks why (RN-15): the reason stays with the document. */
export function PedirMotivo({ titulo, texto, boton, envio, enviar, cerrar }: { titulo: string; texto: ReactNode; boton: string; envio: Envio; enviar: (motivo: string) => void; cerrar: () => void }) {
  const [motivo, setMotivo] = useState('')
  return (
    <Dialogo titulo={titulo} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          enviar(motivo.trim())
        }}
      >
        <p>{texto}</p>
        <Campo etiqueta="Motivo">
          <input className="campo" required maxLength={200} value={motivo} onChange={(e) => setMotivo(e.target.value)} />
        </Campo>
        <Acciones envio={envio} texto={boton} enviando="Anulando…" cancelar={cerrar} listo={!!motivo.trim()} />
      </form>
    </Dialogo>
  )
}

/** Asks before something that is not undone with a click. */
export function Confirmar({ titulo, texto, boton, envio, enviar, cerrar }: { titulo: string; texto: ReactNode; boton: string; envio: Envio; enviar: () => void; cerrar: () => void }) {
  const alEnviar = (e: FormEvent) => {
    e.preventDefault()
    enviar()
  }
  return (
    <Dialogo titulo={titulo} cerrar={cerrar}>
      <form className="formulario" onSubmit={alEnviar}>
        <div>{texto}</div>
        <Acciones envio={envio} texto={boton} cancelar={cerrar} />
      </form>
    </Dialogo>
  )
}
