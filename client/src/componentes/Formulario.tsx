import { useEffect, useId, useRef, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { ErrorApi } from '../api/cliente'
import { mensaje } from './Estado'

// The pieces every form is made of.

/** A label over its field. The field goes inside, so the label works without ids. */
export function Campo({ etiqueta, ayuda, error, children }: { etiqueta: string; ayuda?: ReactNode; error?: string | null; children: ReactNode }) {
  return (
    <label className="fila-campo">
      <span className="campo-etiqueta">{etiqueta}</span>
      {children}
      {error ? <span className="error">{error}</span> : ayuda && <span className="nota">{ayuda}</span>}
    </label>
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

/** A window over the page, with the browser's own <dialog>: it traps the focus and closes with Esc. */
export function Dialogo({ titulo, cerrar, ancho, children }: { titulo: string; cerrar: () => void; ancho?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  const id = useId()
  useEffect(() => {
    const d = ref.current!
    d.showModal()
    return () => d.close()
  }, [])
  return (
    <dialog
      ref={ref}
      className="dialogo"
      data-ancho={ancho || undefined}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault()
        cerrar()
      }}
    >
      <header className="dialogo-cabeza">
        <h2 id={id}>{titulo}</h2>
        <button type="button" className="btn-icono" aria-label="Cerrar" onClick={cerrar}>
          ×
        </button>
      </header>
      {children}
    </dialog>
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
          <input className="campo" required maxLength={200} autoFocus value={motivo} onChange={(e) => setMotivo(e.target.value)} />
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
