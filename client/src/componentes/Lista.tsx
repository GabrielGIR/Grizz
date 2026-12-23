import type { ReactNode } from 'react'
import { Estado } from './Estado'

/** A list served in pages (usePaginas): its loading, failure and emptiness, and the button for the next page. */
export function Lista({
  q,
  vacio,
  children,
}: {
  q: { isPending: boolean; isError: boolean; error: unknown; isPlaceholderData: boolean; hasNextPage: boolean; isFetchingNextPage: boolean; items: unknown[]; refetch: () => unknown; fetchNextPage: () => unknown }
  vacio: { titulo: string; texto?: string }
  children: ReactNode
}) {
  if (q.isPending) return <Estado tipo="cargando" />
  if (q.isError && q.items.length === 0) return <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
  if (q.items.length === 0) return <Estado tipo="vacio" {...vacio} />
  return (
    <div className="lista" data-actualizando={q.isPlaceholderData || undefined}>
      <div className="desplazable">{children}</div>
      {q.hasNextPage && (
        <button type="button" className="btn btn-sec" disabled={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>
          {q.isFetchingNextPage ? 'Cargando…' : 'Ver más'}
        </button>
      )}
    </div>
  )
}
