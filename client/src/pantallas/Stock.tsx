import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import { useCategorias, usePaginas } from '../api/consultas'
import { useCalmo } from '../componentes/calmo'
import { Campo } from '../componentes/Formulario'
import { Lista } from '../componentes/Lista'
import { PestanasStock } from '../componentes/PestanasStock'
import { cantidad, pesos, UNIDADES } from '../formato'
import { puede, useNegocio } from '../negocio'

// What there is of each thing in a branch (CU-11). The cost is only for the owner, the alert is Pro's.

export function Stock() {
  const n = useNegocio()
  const [busqueda, setBusqueda] = useSearchParams()
  const categorias = useCategorias(n.id)
  const [texto, setTexto] = useState('')
  const buscar = useCalmo(texto.trim(), 200)
  const alertas = n.tiene('alertas_stock')
  const bajo = alertas && busqueda.get('ver') === 'bajo'
  const [categoria, setCategoria] = useState('')
  const q = usePaginas(['stock', n.id, n.sucursal.id, buscar, categoria, bajo], (despues) =>
    datos(
      api.GET('/v1/stock', {
        params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, buscar: buscar || undefined, categoria_id: categoria || undefined, bajo_minimo: bajo || undefined, despues } },
      }),
    ),
  )
  const gestiona = puede.gestionar(n.rol)
  const conCosto = puede.verCostos(n.rol)
  const filtra = !!buscar || !!categoria

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Stock</h1>
          <p className="nota">Sucursal {n.sucursal.nombre}</p>
        </div>
      </header>
      <PestanasStock />

      <div className="barra">
        <div className="buscar-en-lista">
          <Campo etiqueta="Buscar">
            <input className="campo" type="search" placeholder="Nombre, SKU o código de barras" value={texto} onChange={(e) => setTexto(e.target.value)} />
          </Campo>
        </div>
        <Campo etiqueta="Categoría">
          <select value={categoria} onChange={(e) => setCategoria(e.target.value)}>
            <option value="">Todas</option>
            {categorias.data?.map((c) => (
              <option key={c.id} value={c.id}>
                {c.nombre}
              </option>
            ))}
          </select>
        </Campo>
        {alertas && (
          <label className="opcion">
            <input type="checkbox" checked={bajo} onChange={(e) => setBusqueda(e.target.checked ? { ver: 'bajo' } : {}, { replace: true })} />
            Solo lo que está por debajo del mínimo
          </label>
        )}
      </div>

      <Lista
        q={q}
        vacio={
          filtra
            ? { titulo: 'Nada coincide con esa búsqueda.' }
            : bajo
              ? { titulo: 'No falta nada: todo está por encima de su mínimo.', texto: 'El mínimo de cada producto se pone en su ficha.' }
              : { titulo: 'Todavía no hay productos.', texto: gestiona ? 'Cargalos en Productos, y después registrá una compra para que tengan stock.' : undefined }
        }
      >
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Producto</th>
              <th scope="col" className="ancha">Categoría</th>
              <th scope="col" className="num">
                Hay
              </th>
              {alertas && (
                <th scope="col" className="num ancha">
                  Mínimo
                </th>
              )}
              <th scope="col" className="num">
                Precio
              </th>
              {conCosto && (
                <th scope="col" className="num ancha">
                  Costo promedio
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {q.items.map((s) => (
              <tr key={s.variante_id}>
                <th scope="row">
                  {gestiona ? <Link to={`movimientos/${s.variante_id}?producto=${s.producto_id}`}>{s.descripcion}</Link> : s.descripcion}
                  {s.sku && <span className="nota sub">{s.sku}</span>}
                </th>
                <td className="ancha">{s.categoria}</td>
                <td className="num">
                  {cantidad(s.cantidad)}
                  {s.unidad !== 'unidad' && ` ${UNIDADES[s.unidad].toLowerCase()}s`}
                  {/* As decimals with the same scale, comparing numbers is exact enough for a mark; the server decides the filter. */}
                  {alertas && s.minimo && Number(s.cantidad) <= Number(s.minimo) && <span className="etiqueta">Falta</span>}
                </td>
                {alertas && <td className="num ancha">{s.minimo ? cantidad(s.minimo) : '—'}</td>}
                <td className="num">{s.precio ? pesos(s.precio) : 'Sin precio'}</td>
                {conCosto && <td className="num ancha">{s.costo_promedio && Number(s.costo_promedio) > 0 ? pesos(s.costo_promedio) : '—'}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </Lista>
    </div>
  )
}
