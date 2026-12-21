import { ErrorApi } from '../api/cliente'

// Loading, failure and emptiness, said plainly and in the same place on every screen.

type Props =
  | { tipo: 'cargando'; texto?: string }
  | { tipo: 'error'; error: unknown; reintentar?: () => void }
  | { tipo: 'vacio'; titulo: string; texto?: string }

export function Estado(p: Props) {
  if (p.tipo === 'cargando')
    return (
      <div className="estado" role="status" aria-live="polite">
        <span className="girando" aria-hidden="true" />
        <p>{p.texto ?? 'Cargando…'}</p>
      </div>
    )
  if (p.tipo === 'vacio')
    return (
      <div className="estado">
        <p className="estado-titulo">{p.titulo}</p>
        {p.texto && <p>{p.texto}</p>}
      </div>
    )
  return (
    <div className="estado" role="alert">
      <p className="estado-titulo">{mensaje(p.error)}</p>
      {p.reintentar && (
        <button type="button" className="btn btn-sec" onClick={p.reintentar}>
          Probar de nuevo
        </button>
      )}
    </div>
  )
}

export const mensaje = (e: unknown) => (e instanceof ErrorApi || e instanceof Error ? e.message : 'Algo salió mal. Probá de nuevo.')
