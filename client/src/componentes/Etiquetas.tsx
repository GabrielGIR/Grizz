import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, datos, h } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { useNegocio } from '../negocio'
import { Estado } from './Estado'
import { Aviso, Dialogo } from './Formulario'

// The three short lists a business names itself: product categories, suppliers and expense categories.
// The API serves them alike, so one window adds, renames and archives in any of them.

type Que = 'categorias' | 'proveedores' | 'gasto-categorias'

export function Etiquetas({ titulo, que, cerrar }: { titulo: string; que: Que; cerrar: () => void }) {
  const n = useNegocio()
  const ruta = `/v1/${que}` as const
  const q = useQuery({
    queryKey: [que, n.id, true],
    queryFn: () => datos(api.GET(ruta, { params: { ...h(n.id), query: { archivadas: true } } })),
  })
  // Names show up in every list: products, purchases, expenses.
  const crear = useCambio(n.id, (nombre: string) => datos(api.POST(ruta, { params: h(n.id), body: { nombre } })), [que])
  const cambiar = useCambio(
    n.id,
    ({ id, ...body }: { id: string; nombre?: string; archivada?: boolean }) => datos(api.PATCH(`${ruta}/{id}` as const, { params: { ...h(n.id), path: { id } }, body })),
    [que, 'productos', 'producto', 'stock', 'compras', 'gastos'],
  )
  const [nueva, setNueva] = useState('')
  const [editando, setEditando] = useState<{ id: string; nombre: string } | null>(null)

  return (
    <Dialogo titulo={titulo} cerrar={cerrar}>
      <div className="formulario">
        <form
          className="barra"
          onSubmit={(e) => {
            e.preventDefault()
            crear.mutate(nueva.trim(), { onSuccess: () => setNueva('') })
          }}
        >
          <input className="campo buscar-en-lista" aria-label="Nombre nuevo" placeholder="Nombre" maxLength={80} value={nueva} onChange={(e) => setNueva(e.target.value)} />
          <button className="btn" disabled={!nueva.trim() || crear.isPending}>
            Agregar
          </button>
        </form>
        <Aviso error={crear.error ?? cambiar.error} />
        {q.isPending && <Estado tipo="cargando" />}
        {q.isError && !q.data && <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />}
        <ul className="etiquetas">
          {q.data?.map((e) =>
            editando?.id === e.id ? (
              <li key={e.id}>
                <form
                  className="barra"
                  onSubmit={(ev) => {
                    ev.preventDefault()
                    cambiar.mutate({ id: e.id, nombre: editando.nombre.trim() }, { onSuccess: () => setEditando(null) })
                  }}
                >
                  <input className="campo buscar-en-lista" aria-label={`Nombre de ${e.nombre}`} maxLength={80} autoFocus value={editando.nombre} onChange={(ev) => setEditando({ id: e.id, nombre: ev.target.value })} />
                  <button className="btn btn-chico" disabled={!editando.nombre.trim() || cambiar.isPending}>
                    Guardar
                  </button>
                </form>
              </li>
            ) : (
              <li key={e.id}>
                <span className={e.archivada ? 'tenue' : undefined}>{e.nombre}</span>
                <span className="etiquetas-acciones">
                  {!e.archivada && (
                    <button type="button" className="link" onClick={() => setEditando({ id: e.id, nombre: e.nombre })}>
                      Renombrar
                    </button>
                  )}
                  <button type="button" className="link" disabled={cambiar.isPending} onClick={() => cambiar.mutate({ id: e.id, archivada: !e.archivada })}>
                    {e.archivada ? 'Volver a usar' : 'Archivar'}
                  </button>
                </span>
              </li>
            ),
          )}
        </ul>
      </div>
    </Dialogo>
  )
}
