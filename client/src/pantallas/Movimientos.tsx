import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { usePaginas } from '../api/consultas'
import { AjusteNuevo } from '../componentes/AjusteNuevo'
import { Lista } from '../componentes/Lista'
import { cantidad, conSigno, fechaHora, pesos } from '../formato'
import { puede, useNegocio } from '../negocio'

// Why there is what there is: every change to the stock of one thing in one branch, from the newest (CU-11).

const TIPOS: Record<S['TipoMovimiento'], string> = {
  carga_inicial: 'Carga inicial',
  compra: 'Compra',
  anulacion_compra: 'Compra anulada',
  venta: 'Venta',
  anulacion_venta: 'Venta anulada',
  devolucion: 'Devolución',
  ajuste: 'Ajuste',
  transferencia_salida: 'Se fue a otra sucursal',
  transferencia_entrada: 'Vino de otra sucursal',
}

/** The screen of the document behind a movement, for the ones that have one. */
function documento(m: S['Movimiento']) {
  if (m.tipo === 'venta' || m.tipo === 'anulacion_venta') return `/ventas/${m.documento_id}`
  if (m.tipo === 'compra' || m.tipo === 'anulacion_compra') return `/compras/${m.documento_id}`
  return null
}

export function Movimientos() {
  const { variante = '' } = useParams()
  const [busqueda] = useSearchParams()
  const producto = busqueda.get('producto')
  const n = useNegocio()
  const [ajustar, setAjustar] = useState(false)
  const conCosto = puede.verCostos(n.rol)
  const q = usePaginas(['movimientos', n.id, n.sucursal.id, variante], (despues) =>
    datos(api.GET('/v1/stock/movimientos', { params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, variante_id: variante, despues } } })),
  )
  const p = useQuery({
    queryKey: ['producto', n.id, producto],
    queryFn: () => datos(api.GET('/v1/productos/{id}', { params: { ...h(n.id), path: { id: producto! } } })),
    enabled: !!producto,
  })
  const v = p.data?.variantes.find((x) => x.id === variante)
  const aca = v?.sucursales.find((s) => s.sucursal_id === n.sucursal.id)
  const nombre = p.data && v ? [p.data.nombre, ...v.valores].join(' · ') : 'Movimientos'

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/stock">← Stock</Link>
          </p>
          <h1>{nombre}</h1>
          <p className="nota">Sucursal {n.sucursal.nombre}</p>
        </div>
        {p.data && v && (
          <div className="acciones">
            {!n.soloLectura && (
              <button type="button" className="btn" onClick={() => setAjustar(true)}>
                Ajustar el stock
              </button>
            )}
            <Link className="btn btn-sec" to={`/productos/${p.data.id}`}>
              Ver el producto
            </Link>
          </div>
        )}
      </header>

      {aca && (
        <dl className="ficha">
          <div>
            <dt>Hay</dt>
            <dd>{cantidad(aca.stock)}</dd>
          </div>
          <div>
            <dt>Precio</dt>
            <dd>{aca.precio ? pesos(aca.precio) : 'Sin precio'}</dd>
          </div>
          {aca.costo_promedio !== undefined && (
            <div>
              <dt>Costo promedio</dt>
              <dd>{pesos(aca.costo_promedio)}</dd>
            </div>
          )}
        </dl>
      )}

      <Lista q={q} vacio={{ titulo: 'Este producto todavía no se movió en esta sucursal.' }}>
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Qué pasó</th>
              <th scope="col" className="ancha">Cuándo</th>
              <th scope="col" className="ancha">Quién</th>
              {conCosto && (
                <th scope="col" className="num ancha">
                  Costo de cada uno
                </th>
              )}
              <th scope="col" className="num">
                Cambio
              </th>
              <th scope="col" className="num">
                Quedó
              </th>
            </tr>
          </thead>
          <tbody>
            {q.items.map((m) => {
              const a = documento(m)
              return (
                <tr key={m.id}>
                  <th scope="row">
                    {a ? <Link to={a}>{TIPOS[m.tipo]}</Link> : TIPOS[m.tipo]}
                    <span className="nota sub angosta">{fechaHora(m.creado_en, n.zona)}</span>
                  </th>
                  <td className="ancha">{fechaHora(m.creado_en, n.zona)}</td>
                  <td className="ancha">{m.usuario}</td>
                  {conCosto && <td className="num ancha">{m.costo_unitario ? pesos(m.costo_unitario) : '—'}</td>}
                  <td className="num">{conSigno(m.cantidad)}</td>
                  <td className="num">{cantidad(m.saldo)}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </Lista>
      {ajustar && v && <AjusteNuevo variante={{ id: v.id, nombre, stock: aca?.stock ?? '0' }} cerrar={() => setAjustar(false)} />}
    </div>
  )
}
