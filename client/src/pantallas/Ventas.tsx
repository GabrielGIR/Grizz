import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { usePaginas } from '../api/consultas'
import { Campo } from '../componentes/Formulario'
import { Estado } from '../componentes/Estado'
import { Lista } from '../componentes/Lista'
import { esCero, fechaHora, fechaLarga, MEDIOS, pesos } from '../formato'
import { puede, useHoy, useNegocio } from '../negocio'

// The sales of a day (CU-16) with what came in by payment method, to check the till against (CU-19).

export function Ventas() {
  const n = useNegocio()
  const [busqueda, setBusqueda] = useSearchParams()
  const hoy = useHoy()
  const numero = busqueda.get('numero') ?? ''
  const fecha = busqueda.get('fecha') ?? hoy
  const todas = busqueda.get('sucursal') === 'todas' && n.rol === 'dueno'
  const sucursal = todas ? undefined : n.sucursal.id
  const ir = (cambios: Record<string, string>) =>
    setBusqueda((b) => Object.fromEntries(Object.entries({ ...Object.fromEntries(b), ...cambios }).filter(([, v]) => v)), { replace: true })

  // A number is looked for in every day: whoever brings the receipt back does not always know which.
  const filtro = { sucursal_id: sucursal, ...(numero ? { numero } : { fecha }) }
  const q = usePaginas(['ventas', n.id, filtro], (despues) => datos(api.GET('/v1/ventas', { params: { ...h(n.id), query: { ...filtro, despues } } })))

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Ventas</h1>
          <p className="nota">{todas ? 'Todas las sucursales' : `Sucursal ${n.sucursal.nombre}`}</p>
        </div>
      </header>

      <div className="barra">
        <Campo etiqueta="Día">
          <input className="campo" type="date" max={hoy} value={fecha} disabled={!!numero} onChange={(e) => ir({ fecha: e.target.value })} />
        </Campo>
        <form
          className="buscar-en-lista"
          onSubmit={(e) => {
            e.preventDefault()
            ir({ numero: String(new FormData(e.currentTarget).get('numero') ?? '').trim() })
          }}
        >
          <Campo etiqueta="Número de comprobante">
            <input key={numero} className="campo" type="search" name="numero" placeholder="0001-00000318, o solo 318" defaultValue={numero} />
          </Campo>
        </form>
        {numero && (
          <button type="button" className="btn btn-sec" onClick={() => ir({ numero: '' })}>
            Ver por día
          </button>
        )}
        {n.rol === 'dueno' && n.sucursales.length > 1 && (
          <label className="opcion">
            <input type="checkbox" checked={todas} onChange={(e) => ir({ sucursal: e.target.checked ? 'todas' : '' })} />
            Todas las sucursales
          </label>
        )}
      </div>

      {puede.gestionar(n.rol) && !numero && <Dia fecha={fecha} sucursal={sucursal} />}

      <Lista q={q} vacio={{ titulo: numero ? `No hay ninguna venta con el número ${numero}.` : fecha === hoy ? 'Todavía no hay ventas hoy.' : `No hubo ventas el ${fechaLarga(fecha)}.` }}>
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Venta</th>
              <th scope="col">Hora</th>
              {todas && <th scope="col" className="ancha">Sucursal</th>}
              <th scope="col" className="ancha">Vendió</th>
              <th scope="col" className="ancha">Pagó con</th>
              <th scope="col" className="num">
                Total
              </th>
            </tr>
          </thead>
          <tbody>
            {q.items.map((v) => (
              <tr key={v.id}>
                <th scope="row">
                  <Link to={`/ventas/${v.id}`}>{v.numero}</Link>
                  {v.anulado_en && <span className="etiqueta">Anulada</span>}
                  {!esCero(v.devuelto) && <span className="etiqueta etiqueta-neutra">Devolvió {pesos(v.devuelto)}</span>}
                  <span className="nota sub angosta">{[pagoCon(v), todas && v.sucursal.nombre].filter(Boolean).join(' · ')}</span>
                </th>
                <td>{numero ? fechaHora(v.creado_en, n.zona) : fechaHora(v.creado_en, n.zona).slice(-5)}</td>
                {todas && <td className="ancha">{v.sucursal.nombre}</td>}
                <td className="ancha">{v.vendedor}</td>
                <td className="ancha">{pagoCon(v)}</td>
                <td className="num">{v.anulado_en ? <s>{pesos(v.total)}</s> : pesos(v.total)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Lista>
    </div>
  )
}

const pagoCon = (v: S['VentaResumen']) => v.medios.map((m) => MEDIOS[m]).join(', ')

function Dia({ fecha, sucursal }: { fecha: string; sucursal?: string }) {
  const n = useNegocio()
  const q = useQuery({
    queryKey: ['dia', n.id, fecha, sucursal],
    queryFn: () => datos(api.GET('/v1/reportes/dia', { params: { ...h(n.id), query: { fecha, sucursal_id: sucursal } } })),
  })
  if (q.isPending) return <Estado tipo="cargando" texto="Sumando el día…" />
  if (q.isError) return <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
  const d = q.data
  return (
    <section className="bloque" aria-labelledby="t-dia">
      <h2 id="t-dia">Entró el {fechaLarga(d.fecha)}</h2>
      <ul className="kpis">
        <li>
          <span className="kpi-etiqueta">
            {d.ventas === 1 ? '1 venta' : `${d.ventas} ventas`}
          </span>
          <span className="kpi-valor">{pesos(d.vendido)}</span>
        </li>
        <li>
          <span className="kpi-etiqueta">Devoluciones del día</span>
          <span className="kpi-valor">{pesos(d.devuelto)}</span>
        </li>
        <li>
          <span className="kpi-etiqueta">Quedó</span>
          <span className="kpi-valor">{pesos(d.neto)}</span>
        </li>
      </ul>
      {d.por_medio.length > 0 && (
        <div className="desplazable">
          <table className="tabla">
            <thead>
              <tr>
                <th scope="col">Medio de pago</th>
                <th scope="col" className="num ancha">
                  Vendido
                </th>
                <th scope="col" className="num ancha">
                  Devuelto
                </th>
                <th scope="col" className="num">
                  Queda
                </th>
              </tr>
            </thead>
            <tbody>
              {d.por_medio.map((m) => (
                <tr key={m.medio}>
                  <th scope="row">
                    {MEDIOS[m.medio]}
                    {!esCero(m.devuelto) && (
                      <span className="nota sub angosta">
                        Entraron {pesos(m.vendido)}, devolviste {pesos(m.devuelto)}
                      </span>
                    )}
                  </th>
                  <td className="num ancha">{pesos(m.vendido)}</td>
                  <td className="num ancha">{pesos(m.devuelto)}</td>
                  <td className="num">{pesos(m.neto)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
