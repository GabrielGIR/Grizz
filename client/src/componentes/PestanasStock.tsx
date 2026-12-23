import { NavLink } from 'react-router'
import { puede, useNegocio } from '../negocio'

/** The screens of the stock, for who can move it. */
export function PestanasStock() {
  const n = useNegocio()
  if (!puede.gestionar(n.rol)) return null
  return (
    <nav className="pestanas" aria-label="Stock">
      <NavLink to="/stock" end>
        Qué hay
      </NavLink>
      <NavLink to="/stock/ajustes">Ajustes</NavLink>
      {n.sucursales.length > 1 && <NavLink to="/stock/transferencias">Transferencias</NavLink>}
    </nav>
  )
}
