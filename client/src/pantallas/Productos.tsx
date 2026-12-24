import { useState } from 'react'
import { Link } from 'react-router'
import { api, datos, h } from '../api/cliente'
import { useCategorias, usePaginas } from '../api/consultas'
import { useCalmo } from '../componentes/calmo'
import { Etiquetas } from '../componentes/Etiquetas'
import { Campo } from '../componentes/Formulario'
import { Lista } from '../componentes/Lista'
import { cantidad, pesos } from '../formato'
import { puede, useNegocio } from '../negocio'

// The catalogue (CU-06): shared by every branch, each with its own prices and stock.

export function Productos() {
  const n = useNegocio()
  const [texto, setTexto] = useState('')
  const buscar = useCalmo(texto.trim(), 200)
  const [categoria, setCategoria] = useState('')
  const [archivados, setArchivados] = useState(false)
  const [editarCategorias, setEditarCategorias] = useState(false)
  const categorias = useCategorias(n.id)
  const q = usePaginas(['productos', n.id, n.sucursal.id, buscar, categoria, archivados], (despues) =>
    datos(
      api.GET('/v1/productos', {
        params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, buscar: buscar || undefined, categoria_id: categoria || undefined, archivados: archivados || undefined, despues } },
      }),
    ),
  )
  const gestiona = puede.gestionar(n.rol) && !n.soloLectura

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>Productos</h1>
          <p className="nota">Con el precio y el stock de {n.sucursal.nombre}</p>
        </div>
        {gestiona && (
          <div className="acciones">
            <Link className="btn" to="nuevo">
              Crear un producto
            </Link>
            {n.rol === 'dueno' && (
              <Link className="btn btn-sec" to="importar">
                Importar una planilla
              </Link>
            )}
            <Link className="btn btn-sec" to="precios">
              Aumentar precios
            </Link>
            <button type="button" className="btn btn-sec" onClick={() => setEditarCategorias(true)}>
              Categorías
            </button>
          </div>
        )}
      </header>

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
        {puede.gestionar(n.rol) && (
          <label className="opcion">
            <input type="checkbox" checked={archivados} onChange={(e) => setArchivados(e.target.checked)} />
            Ver los archivados
          </label>
        )}
      </div>

      <Lista
        q={q}
        vacio={
          buscar || categoria || archivados
            ? { titulo: 'Nada coincide con esa búsqueda.' }
            : { titulo: 'Todavía no hay productos.', texto: gestiona ? 'Crealos de a uno o, si ya los tenés en Excel, importá la planilla con sus precios, costos y stock.' : undefined }
        }
      >
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Producto</th>
              <th scope="col" className="ancha">Categoría</th>
              <th scope="col" className="num ancha">
                Variantes
              </th>
              <th scope="col" className="num">
                Precio
              </th>
              <th scope="col" className="num">
                Stock
              </th>
            </tr>
          </thead>
          <tbody>
            {q.items.map((p) => (
              <tr key={p.id}>
                <th scope="row">
                  <Link to={p.id}>{p.nombre}</Link>
                  {p.archivado && <span className="etiqueta etiqueta-neutra">Archivado</span>}
                </th>
                <td className="ancha">{p.categoria.nombre}</td>
                <td className="num ancha">{p.variantes}</td>
                <td className="num">
                  {!p.precio_desde ? 'Sin precio' : p.precio_desde === p.precio_hasta || !p.precio_hasta ? pesos(p.precio_desde) : `${pesos(p.precio_desde)} a ${pesos(p.precio_hasta)}`}
                </td>
                <td className="num">{cantidad(p.stock)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Lista>
      {editarCategorias && <Etiquetas titulo="Categorías" que="categorias" cerrar={() => setEditarCategorias(false)} />}
    </div>
  )
}
