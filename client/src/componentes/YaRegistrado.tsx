import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { api, datos, h } from '../api/cliente'
import { pesos } from '../formato'
import { useNegocio } from '../negocio'

/**
 * The connection dropped, the person changed something and sent it again, and it turns out that the first attempt did
 * arrive. It says which one it is, and lets the person decide if what is on screen is another.
 */
export function YaRegistrado({ que, id, otra, deCero }: { que: 'venta' | 'compra'; id: string; otra: () => void; deCero: () => void }) {
  const n = useNegocio()
  const q = useQuery({
    queryKey: [que, n.id, id],
    queryFn: async (): Promise<{ numero: string; total?: string }> => {
      const params = { ...h(n.id), path: { id } }
      return que === 'venta' ? datos(api.GET('/v1/ventas/{id}', { params })) : datos(api.GET('/v1/compras/{id}', { params }))
    },
  })
  return (
    <div className="recuadro ya-registrado" role="alert">
      <p>
        El intento anterior sí se había registrado
        {q.data && (
          <>
            : es la {que} <Link to={`/${que}s/${id}`}>{q.data.numero}</Link>
            {q.data.total && `, por ${pesos(q.data.total)}`}
          </>
        )}
        . Si lo de acá es lo mismo, empezá de cero.
      </p>
      <div className="acciones">
        <button type="button" className="btn btn-chico" onClick={deCero}>
          Empezar de cero
        </button>
        <button type="button" className="btn btn-sec btn-chico" onClick={otra}>
          Es otra {que}: seguir con esta
        </button>
      </div>
    </div>
  )
}
