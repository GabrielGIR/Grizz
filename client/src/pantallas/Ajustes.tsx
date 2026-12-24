import { useState } from 'react'
import { api, datos, h } from '../api/cliente'
import { usePaginas } from '../api/consultas'
import { AjusteNuevo, MOTIVOS } from '../componentes/AjusteNuevo'
import { Lista } from '../componentes/Lista'
import { PestanasStock } from '../componentes/PestanasStock'
import { conSigno, fechaHora } from '../formato'
import { useNegocio } from '../negocio'

/** What was corrected by hand, and why (CU-09). An adjustment is not voided: another one undoes it. */
export function Ajustes() {
  const n = useNegocio()
  const [nuevo, setNuevo] = useState(false)
  const q = usePaginas(['ajustes', n.id, n.sucursal.id], (despues) => datos(api.GET('/v1/ajustes', { params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, despues } } })))
  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Ajustes</h1>
          <p className="nota">Sucursal {n.sucursal.nombre}</p>
        </div>
        {!n.soloLectura && (
          <div className="acciones">
            <button type="button" className="btn" onClick={() => setNuevo(true)}>
              Ajustar el stock
            </button>
          </div>
        )}
      </header>
      <PestanasStock />
      <Lista q={q} vacio={{ titulo: 'Todavía no hay ajustes.', texto: 'Sirven para lo que no es una compra ni una venta: algo que se rompió, se venció o no aparece al contar.' }}>
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Producto</th>
              <th scope="col">Qué pasó</th>
              <th scope="col" className="ancha">Cuándo</th>
              <th scope="col" className="ancha">Quién</th>
              <th scope="col" className="num">
                Cambio
              </th>
            </tr>
          </thead>
          <tbody>
            {q.items.map((a) => (
              <tr key={a.id}>
                <th scope="row">
                  {a.descripcion}
                  <span className="nota sub angosta">{fechaHora(a.creado_en, n.zona)}</span>
                </th>
                <td>
                  {MOTIVOS[a.motivo]}
                  {a.detalle && <span className="nota sub">{a.detalle}</span>}
                </td>
                <td className="ancha">{fechaHora(a.creado_en, n.zona)}</td>
                <td className="ancha">{a.usuario}</td>
                <td className="num">{conSigno(a.cantidad)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Lista>
      {nuevo && <AjusteNuevo cerrar={() => setNuevo(false)} />}
    </div>
  )
}
