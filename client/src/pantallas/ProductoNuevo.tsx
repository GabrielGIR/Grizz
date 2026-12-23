import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { DatosProducto } from '../componentes/DatosProducto'
import type { Datos } from '../componentes/DatosProducto'
import { Acciones, Campo } from '../componentes/Formulario'
import { esCero, leerMonto, UNIDADES } from '../formato'
import { useNegocio } from '../negocio'

// A new product (CU-06). What comes in sizes or colours names each attribute and its values; every combination is
// a variant, with its own price and codes.

type Atributo = { nombre: string; valores: string }
type Fila = { precio?: string; sku: string; codigo_barras: string; fuera?: boolean }

const SEPARADOR = ' · '
const VACIA: Fila = { sku: '', codigo_barras: '' }

/** "S, M,L" → S M L, without repeats. */
const valoresDe = (a: Atributo) => [...new Set(a.valores.split(',').map((v) => v.trim()).filter(Boolean))]

/** Every combination of the values: [S, M] × [Rojo] → S Rojo, M Rojo. Without attributes there is one, with no values. */
const combinar = (as: Atributo[]) => as.reduce<string[][]>((filas, a) => filas.flatMap((f) => valoresDe(a).map((v) => [...f, v])), [[]])

export function ProductoNuevo() {
  const n = useNegocio()
  const ir = useNavigate()
  const cliente = useQueryClient()
  const [d, setD] = useState<Datos>({ nombre: '', categoria_id: '', descripcion: '', alicuota_iva: '21' })
  const [unidad, setUnidad] = useState<S['Unidad']>('unidad')
  const [atributos, setAtributos] = useState<Atributo[]>([])
  const [precio, setPrecio] = useState('')
  const [filas, setFilas] = useState<Record<string, Fila>>({})
  const envio = useCambio(n.id, (body: S['ProductoNuevo']) => datos(api.POST('/v1/productos', { params: h(n.id), body })), ['productos', 'variantes', 'stock'])

  const usados = atributos.filter((a) => a.nombre.trim() && valoresDe(a).length)
  const incompleto = usados.length < atributos.length
  const combinaciones = combinar(usados)
  const fila = (clave: string) => filas[clave] ?? VACIA
  const poner = (clave: string, cambio: Partial<Fila>) => setFilas({ ...filas, [clave]: { ...fila(clave), ...cambio } })
  // A price typed for one variant wins over the one for all.
  const variantes = combinaciones
    .map((valores) => ({ valores, ...fila(valores.join(SEPARADOR)) }))
    .filter((v) => !v.fuera)
    .map((v) => ({ valores: v.valores, precio: leerMonto(v.precio ?? precio), sku: v.sku.trim(), codigo_barras: v.codigo_barras.trim() }))
  const listo =
    !!d.nombre.trim() && !!d.categoria_id && !incompleto && variantes.length > 0 && variantes.length <= 200 && variantes.every((v) => v.precio && !esCero(v.precio))

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/productos">← Productos</Link>
          </p>
          <h1>Crear un producto</h1>
        </div>
      </header>
      <form
        className="bloque formulario formulario-ancho"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(
            {
              ...d,
              nombre: d.nombre.trim(),
              descripcion: d.descripcion.trim(),
              unidad,
              atributos: usados.map((a) => a.nombre.trim()),
              variantes: variantes.map((v) => ({ ...v, precio: v.precio! })),
            },
            {
              onSuccess: (p) => {
                cliente.setQueryData(['producto', n.id, p.id], p)
                ir(`/productos/${p.id}`, { replace: true })
              },
            },
          )
        }}
      >
        <DatosProducto datos={d} cambiar={setD}>
          <Campo etiqueta="Se vende por" ayuda="Después no se puede cambiar.">
            <select value={unidad} onChange={(e) => setUnidad(e.target.value as S['Unidad'])}>
              {Object.entries(UNIDADES).map(([u, t]) => (
                <option key={u} value={u}>
                  {t}
                </option>
              ))}
            </select>
          </Campo>
        </DatosProducto>

        <fieldset className="atributos">
          <legend className="campo-etiqueta">¿Viene en talles, colores o medidas?</legend>
          {atributos.map((a, i) => (
            <div key={i} className="atributo">
              <Campo etiqueta="Qué cambia">
                <input
                  className="campo"
                  maxLength={40}
                  placeholder={['Talle', 'Color', 'Medida'][i]}
                  autoFocus
                  value={a.nombre}
                  onChange={(e) => setAtributos(atributos.map((x, j) => (j === i ? { ...x, nombre: e.target.value } : x)))}
                />
              </Campo>
              <Campo etiqueta="Opciones, separadas por comas">
                <input
                  className="campo"
                  placeholder={['S, M, L', 'Negro, Rojo', '10 cm, 20 cm'][i]}
                  value={a.valores}
                  onChange={(e) => setAtributos(atributos.map((x, j) => (j === i ? { ...x, valores: e.target.value } : x)))}
                />
              </Campo>
              <button type="button" className="btn-icono" aria-label={`Quitar ${a.nombre || 'esta opción'}`} onClick={() => setAtributos(atributos.filter((_, j) => j !== i))}>
                ×
              </button>
            </div>
          ))}
          {atributos.length < 3 && (
            <button type="button" className="btn btn-sec btn-chico" onClick={() => setAtributos([...atributos, { nombre: '', valores: '' }])}>
              {atributos.length ? 'Agregar otra diferencia' : 'Sí, agregar opciones'}
            </button>
          )}
        </fieldset>

        <Campo
          etiqueta={usados.length ? 'Precio para todas las variantes' : 'Precio'}
          ayuda={`Final, con IVA incluido. ${n.rol === 'dueno' && n.sucursales.length > 1 ? 'Vale en todas las sucursales; después podés cambiarlo en cada una.' : n.sucursales.length > 1 ? `Vale en ${n.sucursal.nombre}.` : ''}`}
        >
          <input className="campo campo-monto" inputMode="decimal" placeholder="$" aria-invalid={(!!precio && !leerMonto(precio)) || undefined} value={precio} onChange={(e) => setPrecio(e.target.value)} />
        </Campo>

        {usados.length === 0 ? (
          <div className="campos">
            <Campo etiqueta="SKU" ayuda="Opcional. Tu código interno.">
              <input className="campo" maxLength={60} value={fila('').sku} onChange={(e) => poner('', { sku: e.target.value })} />
            </Campo>
            <Campo etiqueta="Código de barras" ayuda="Opcional. Podés leerlo con el lector.">
              <input
                className="campo"
                maxLength={60}
                value={fila('').codigo_barras}
                onChange={(e) => poner('', { codigo_barras: e.target.value })}
                // A scanner ends with Enter, which would send the form half filled.
                onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
              />
            </Campo>
          </div>
        ) : combinaciones.length > 200 ? (
          <p className="error">Son {combinaciones.length} variantes y un producto puede tener hasta 200. Dividilo en varios productos.</p>
        ) : (
          <div className="desplazable">
            <table className="tabla tabla-campos">
              <thead>
                <tr>
                  <th scope="col">Variante</th>
                  <th scope="col">Precio</th>
                  <th scope="col">SKU</th>
                  <th scope="col">Código de barras</th>
                  <th scope="col">
                    <span className="sr-only">Quitar</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {combinaciones.map((valores) => {
                  const clave = valores.join(SEPARADOR)
                  const f = fila(clave)
                  return (
                    <tr key={clave} data-anulado={f.fuera || undefined}>
                      <th scope="row">{clave}</th>
                      <td>
                        <input className="campo" inputMode="decimal" aria-label={`Precio de ${clave}`} disabled={f.fuera} placeholder={precio || '$'} value={f.precio ?? ''} onChange={(e) => poner(clave, { precio: e.target.value || undefined })} />
                      </td>
                      <td>
                        <input className="campo" maxLength={60} aria-label={`SKU de ${clave}`} disabled={f.fuera} value={f.sku} onChange={(e) => poner(clave, { sku: e.target.value })} />
                      </td>
                      <td>
                        <input
                          className="campo"
                          maxLength={60}
                          aria-label={`Código de barras de ${clave}`}
                          disabled={f.fuera}
                          value={f.codigo_barras}
                          onChange={(e) => poner(clave, { codigo_barras: e.target.value })}
                          onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
                        />
                      </td>
                      <td className="num">
                        <button type="button" className="link" onClick={() => poner(clave, { fuera: !f.fuera })}>
                          {f.fuera ? 'Sí la tengo' : 'No la tengo'}
                        </button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <p className="nota">El stock entra después, con una compra: así Grizz sabe cuánto te costó.</p>
        <Acciones envio={envio} texto="Crear el producto" enviando="Creando…" listo={listo} />
      </form>
    </div>
  )
}
