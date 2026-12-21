import { useParams } from 'react-router'
import { Estado } from '../componentes/Estado'
import { SECCIONES, useNegocio } from '../negocio'

// Sections of the frame not built yet: they say so, and which use cases they will cover.

const PROXIMAS: Record<string, [string, string]> = {
  'ventas-del-dia': ['Ventas del día', 'El total vendido y devuelto por medio de pago, para controlar la caja (CU-19).'],
  productos: ['Productos y stock', 'Catálogo, stock por sucursal, alertas de stock y aumentos con vista previa (CU-06, CU-20, CU-21).'],
  compras: ['Compras', 'Compras, ajustes y transferencias entre sucursales (CU-08 a CU-11).'],
  gastos: ['Gastos', 'Alquiler, sueldos, servicios y el resto de los gastos del mes (CU-17).'],
  equipo: ['Equipo', 'Invitaciones por link, roles y sucursales de cada persona (CU-02 a CU-05).'],
  plan: ['Plan y datos', 'Tu plan, la exportación de tus datos y la baja de la cuenta (CU-22 a CU-24).'],
}

export function Proxima() {
  const { seccion = '' } = useParams()
  const { rol } = useNegocio()
  const p = PROXIMAS[seccion]
  if (!p) return <Estado tipo="vacio" titulo="Esta página no existe." />
  // The menu hides what a role cannot open; an address typed by hand gets the same answer. The API checks it again.
  if (!SECCIONES.find((s) => s.a === '/' + seccion)?.roles.includes(rol))
    return <Estado tipo="vacio" titulo="Esta sección no es para tu rol." texto="Si la necesitás, pedile al dueño del negocio que te cambie el rol." />
  return (
    <div className="pagina">
      <h1>{p[0]}</h1>
      <Estado tipo="vacio" titulo="Esta pantalla viene en la próxima entrega." texto={p[1]} />
    </div>
  )
}
