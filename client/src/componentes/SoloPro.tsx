import { Link } from 'react-router'
import { useNegocio } from '../negocio'

/** In place of something the plan does not bring: what it does, and where to get it. */
export function SoloPro({ titulo, texto }: { titulo: string; texto: string }) {
  const { rol } = useNegocio()
  return (
    <div className="estado">
      <p className="estado-titulo">{titulo}</p>
      <p>{texto}</p>
      {rol === 'dueno' ? (
        <Link className="btn" to="/negocio">
          Ver los planes
        </Link>
      ) : (
        <p className="nota">Lo elige el dueño del negocio.</p>
      )}
    </div>
  )
}
