import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import { usePaginas } from '../api/consultas'
import { Etiquetas } from '../componentes/Etiquetas'
import { Lista } from '../componentes/Lista'
import { fechaHora, pesos } from '../formato'
import { useNegocio } from '../negocio'

// What was bought, from the newest (CU-08). It is what raises the stock and sets its cost.

export function Compras() {
  const n = useNegocio()
  const [busqueda, setBusqueda] = useSearchParams()
  const todas = n.rol === 'dueno' && busqueda.get('sucursal') === 'todas'
  const sucursal = todas ? undefined : n.sucursal.id
  const [proveedores, setProveedores] = useState(false)
  const q = usePaginas(['compras', n.id, sucursal], (despues) => datos(api.GET('/v1/compras', { params: { ...h(n.id), query: { sucursal_id: sucursal, despues } } })))

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Compras</h1>
          <p className="nota">{todas ? 'Todas las sucursales' : `Sucursal ${n.sucursal.nombre}`}</p>
        </div>
        {!n.soloLectura && (
          <div className="acciones">
            <Link className="btn" to="nueva">
              Cargar una compra
            </Link>
            <button type="button" className="btn btn-sec" onClick={() => setProveedores(true)}>
              Proveedores
            </button>
          </div>
        )}
      </header>
      {n.rol === 'dueno' && n.sucursales.length > 1 && (
        <label className="opcion">
          <input type="checkbox" checked={todas} onChange={(e) => setBusqueda(e.target.checked ? { sucursal: 'todas' } : {}, { replace: true })} />
          Todas las sucursales
        </label>
      )}

      <Lista q={q} vacio={{ titulo: 'Todavía no hay compras.', texto: 'Al cargar una, sube el stock y Grizz calcula cuánto te cuesta cada producto. Sin costos no hay ganancia que mostrar.' }}>
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Compra</th>
              <th scope="col" className="ancha">
                Fecha
              </th>
              <th scope="col" className="ancha">Proveedor</th>
              {todas && <th scope="col">Sucursal</th>}
              <th scope="col" className="ancha">Cargó</th>
              <th scope="col" className="num">
                Total
              </th>
            </tr>
          </thead>
          <tbody>
            {q.items.map((c) => (
              <tr key={c.id}>
                <th scope="row">
                  <Link to={c.id}>{c.numero}</Link>
                  {c.anulado_en && <span className="etiqueta">Anulada</span>}
                  <span className="nota sub angosta">
                    {c.proveedor && `${c.proveedor.nombre} · `}
                    {fechaHora(c.creado_en, n.zona)}
                  </span>
                </th>
                <td className="ancha">{fechaHora(c.creado_en, n.zona)}</td>
                <td className="ancha">{c.proveedor?.nombre ?? '—'}</td>
                {todas && <td>{c.sucursal.nombre}</td>}
                <td className="ancha">{c.usuario}</td>
                <td className="num">{c.total === undefined ? '—' : c.anulado_en ? <s>{pesos(c.total)}</s> : pesos(c.total)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Lista>
      {proveedores && <Etiquetas titulo="Proveedores" que="proveedores" cerrar={() => setProveedores(false)} />}
    </div>
  )
}
