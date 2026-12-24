import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio } from '../api/consultas'
import { DatosProducto } from '../componentes/DatosProducto'
import type { Datos } from '../componentes/DatosProducto'
import { Estado } from '../componentes/Estado'
import { Acciones, Aviso, Campo, Dialogo } from '../componentes/Formulario'
import { cantidad, esCero, leerCantidad, leerMonto, paraEditar, pesos, UNIDADES } from '../formato'
import { puede, useNegocio } from '../negocio'

// One product: its data, and each variant with its price, stock and minimum in the branch on screen.

const CAMBIA = ['productos', 'variantes', 'stock']

/** A change that answers with the whole product: it goes straight to the screen. */
function useCambiarProducto<Pedido>(enviar: (p: Pedido) => Promise<S['Producto']>) {
  const n = useNegocio()
  const cliente = useQueryClient()
  return useCambio(
    n.id,
    async (p: Pedido) => {
      const nuevo = await enviar(p)
      cliente.setQueryData(['producto', n.id, nuevo.id], nuevo)
      return nuevo
    },
    CAMBIA,
  )
}

type Ventana = { que: 'datos' } | { que: 'agregar' } | { que: 'variante' | 'precio' | 'minimo'; v: S['Variante'] }

export function ProductoDetalle() {
  const { id = '' } = useParams()
  const n = useNegocio()
  const [abierto, setAbierto] = useState<Ventana | null>(null)
  const [archivadas, setArchivadas] = useState(false)
  const cerrar = () => setAbierto(null)
  const q = useQuery({ queryKey: ['producto', n.id, id], queryFn: () => datos(api.GET('/v1/productos/{id}', { params: { ...h(n.id), path: { id } } })) })
  const archivar = useCambiarProducto((archivado: boolean) => datos(api.PATCH('/v1/productos/{id}', { params: { ...h(n.id), path: { id } }, body: { archivado } })))
  const archivarVariante = useCambiarProducto((v: S['Variante']) =>
    datos(api.PATCH('/v1/variantes/{id}', { params: { ...h(n.id), path: { id: v.id } }, body: { archivada: !v.archivada } })),
  )

  if (q.isPending) return <Estado tipo="cargando" />
  if (q.isError) return <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
  const p = q.data
  const edita = puede.gestionar(n.rol) && !n.soloLectura
  const alertas = n.tiene('alertas_stock')
  const conCosto = puede.verCostos(n.rol)
  const visibles = p.variantes.filter((v) => archivadas || !v.archivada)
  const hayArchivadas = p.variantes.some((v) => v.archivada)
  const nombreDe = (v: S['Variante']) => v.valores.join(' · ') || p.nombre

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <p className="nota">
            <Link to="/productos">← Productos</Link>
          </p>
          <h1>
            {p.nombre}
            {p.archivado && <span className="etiqueta etiqueta-neutra">Archivado</span>}
          </h1>
          <p className="nota">
            {p.categoria.nombre}. Se vende por {UNIDADES[p.unidad].toLowerCase()}.
          </p>
          {p.descripcion && <p>{p.descripcion}</p>}
        </div>
        {edita && (
          <div className="acciones">
            <button type="button" className="btn btn-sec" onClick={() => setAbierto({ que: 'datos' })}>
              Editar
            </button>
            {p.atributos.length > 0 && !p.archivado && (
              <button type="button" className="btn btn-sec" onClick={() => setAbierto({ que: 'agregar' })}>
                Agregar una variante
              </button>
            )}
            <button type="button" className="btn btn-sec" disabled={archivar.isPending} onClick={() => archivar.mutate(!p.archivado)}>
              {p.archivado ? 'Volver a vender' : 'Archivar'}
            </button>
          </div>
        )}
      </header>
      <Aviso error={archivar.error ?? archivarVariante.error} />

      <section className="bloque" aria-labelledby="t-variantes">
        <h2 id="t-variantes">En {n.sucursal.nombre}</h2>
        <div className="desplazable">
          <table className="tabla fichas">
            <thead>
              <tr>
                <th scope="col">{p.atributos.join(' · ') || 'Producto'}</th>
                <th scope="col" className="ancha">Códigos</th>
                <th scope="col" className="num">
                  Precio
                </th>
                <th scope="col" className="num">
                  Stock
                </th>
                {alertas && (
                  <th scope="col" className="num">
                    Mínimo
                  </th>
                )}
                {conCosto && (
                  <th scope="col" className="num ancha">
                    Costo promedio
                  </th>
                )}
                {edita && (
                  <th scope="col">
                    <span className="sr-only">Acciones</span>
                  </th>
                )}
              </tr>
            </thead>
            <tbody>
              {visibles.map((v) => {
                const s = v.sucursales.find((x) => x.sucursal_id === n.sucursal.id)
                return (
                  <tr key={v.id}>
                    <th scope="row">
                      {puede.gestionar(n.rol) ? <Link to={`/stock/movimientos/${v.id}?producto=${p.id}`}>{nombreDe(v)}</Link> : nombreDe(v)}
                      {v.archivada && <span className="etiqueta etiqueta-neutra">Archivada</span>}
                    </th>
                    <td className="ancha">
                      {v.sku}
                      {v.codigo_barras && <span className="nota sub">{v.codigo_barras}</span>}
                    </td>
                    <td className="num" data-que="Precio">
                      {s?.precio ? pesos(s.precio) : 'Sin precio'}
                      {edita && !v.archivada && (
                        <button type="button" className="link sub" onClick={() => setAbierto({ que: 'precio', v })}>
                          {s?.precio ? 'Cambiar' : 'Poner precio'}
                        </button>
                      )}
                    </td>
                    <td className="num" data-que="Stock">
                      {cantidad(s?.stock ?? '0')}
                    </td>
                    {alertas && (
                      <td className="num" data-que="Mínimo">
                        {s?.minimo ? cantidad(s.minimo) : '—'}
                        {edita && !v.archivada && (
                          <button type="button" className="link sub" onClick={() => setAbierto({ que: 'minimo', v })}>
                            {s?.minimo ? 'Cambiar' : 'Avisarme'}
                          </button>
                        )}
                      </td>
                    )}
                    {conCosto && <td className="num ancha">{s?.costo_promedio && !esCero(s.costo_promedio) ? pesos(s.costo_promedio) : '—'}</td>}
                    {edita && (
                      <td className="num">
                        <span className="etiquetas-acciones">
                          <button type="button" className="link" onClick={() => setAbierto({ que: 'variante', v })}>
                            Editar
                          </button>
                          {p.variantes.length > 1 && (
                            <button type="button" className="link" disabled={archivarVariante.isPending} onClick={() => archivarVariante.mutate(v)}>
                              {v.archivada ? 'Volver a vender' : 'Archivar'}
                            </button>
                          )}
                        </span>
                      </td>
                    )}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        {hayArchivadas && (
          <label className="opcion btn-abajo">
            <input type="checkbox" checked={archivadas} onChange={(e) => setArchivadas(e.target.checked)} />
            Ver las variantes archivadas
          </label>
        )}
      </section>

      {abierto?.que === 'datos' && <EditarDatos p={p} cerrar={cerrar} />}
      {abierto?.que === 'agregar' && <Agregar p={p} cerrar={cerrar} />}
      {abierto?.que === 'variante' && <EditarVariante p={p} v={abierto.v} cerrar={cerrar} />}
      {abierto?.que === 'precio' && <Precio p={p} v={abierto.v} nombre={nombreDe(abierto.v)} cerrar={cerrar} />}
      {abierto?.que === 'minimo' && <Minimo v={abierto.v} nombre={nombreDe(abierto.v)} cerrar={cerrar} />}
    </div>
  )
}

function EditarDatos({ p, cerrar }: { p: S['Producto']; cerrar: () => void }) {
  const n = useNegocio()
  const [d, setD] = useState<Datos>({ nombre: p.nombre, categoria_id: p.categoria.id, descripcion: p.descripcion, alicuota_iva: p.alicuota_iva })
  const [atributos, setAtributos] = useState(p.atributos)
  const envio = useCambiarProducto((body: S['ProductoCambios']) => datos(api.PATCH('/v1/productos/{id}', { params: { ...h(n.id), path: { id: p.id } }, body })))
  return (
    <Dialogo titulo={`Editar ${p.nombre}`} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          // Only what changed: a manager may not rename a product that other branches sell, but may fix the rest.
          const nombre = d.nombre.trim()
          envio.mutate(
            {
              ...(nombre !== p.nombre && { nombre }),
              ...(d.categoria_id !== p.categoria.id && { categoria_id: d.categoria_id }),
              ...(d.descripcion.trim() !== p.descripcion && { descripcion: d.descripcion.trim() }),
              ...(d.alicuota_iva !== p.alicuota_iva && { alicuota_iva: d.alicuota_iva }),
              ...(atributos.some((a, i) => a !== p.atributos[i]) && { atributos: atributos.map((a) => a.trim()) }),
            },
            { onSuccess: cerrar },
          )
        }}
      >
        <DatosProducto datos={d} cambiar={setD}>
          {atributos.map((a, i) => (
            <Campo key={i} etiqueta={`Qué cambia${atributos.length > 1 ? ` (${i + 1})` : ''}`}>
              <input className="campo" required maxLength={40} value={a} onChange={(e) => setAtributos(atributos.map((x, j) => (j === i ? e.target.value : x)))} />
            </Campo>
          ))}
        </DatosProducto>
        <Acciones envio={envio} texto="Guardar" cancelar={cerrar} listo={!!d.nombre.trim() && !!d.categoria_id && atributos.every((a) => a.trim())} />
      </form>
    </Dialogo>
  )
}

/** The values and the codes of a variant, for adding one and for changing it. */
function CamposVariante({ atributos, valores, codigos }: { atributos: string[]; valores?: string[]; codigos?: S['Variante'] }) {
  return (
    <>
      {atributos.map((a, i) => (
        <Campo key={i} etiqueta={a}>
          <input className="campo" name={`valor${i}`} required maxLength={60} autoFocus={i === 0} defaultValue={valores?.[i]} />
        </Campo>
      ))}
      <div className="campos">
        <Campo etiqueta="SKU" ayuda="Opcional.">
          <input className="campo" name="sku" maxLength={60} defaultValue={codigos?.sku ?? ''} />
        </Campo>
        <Campo etiqueta="Código de barras" ayuda="Opcional.">
          <input className="campo" name="codigo_barras" maxLength={60} defaultValue={codigos?.codigo_barras ?? ''} onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()} />
        </Campo>
      </div>
    </>
  )
}

const leerVariante = (form: HTMLFormElement, atributos: string[]) => {
  const f = new FormData(form)
  const t = (k: string) => String(f.get(k) ?? '').trim()
  return { valores: atributos.map((_, i) => t(`valor${i}`)), sku: t('sku'), codigo_barras: t('codigo_barras') }
}

function Agregar({ p, cerrar }: { p: S['Producto']; cerrar: () => void }) {
  const n = useNegocio()
  const [precio, setPrecio] = useState('')
  const envio = useCambiarProducto((body: S['VarianteNueva']) => datos(api.POST('/v1/productos/{id}/variantes', { params: { ...h(n.id), path: { id: p.id } }, body })))
  const leido = leerMonto(precio)
  return (
    <Dialogo titulo="Agregar una variante" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate({ ...leerVariante(e.currentTarget, p.atributos), precio: leido! }, { onSuccess: cerrar })
        }}
      >
        <CamposVariante atributos={p.atributos} />
        <Campo etiqueta="Precio" ayuda="Final, con IVA incluido.">
          <input className="campo" inputMode="decimal" required placeholder="$" value={precio} onChange={(e) => setPrecio(e.target.value)} />
        </Campo>
        <Acciones envio={envio} texto="Agregar" cancelar={cerrar} listo={!!leido && !esCero(leido)} />
      </form>
    </Dialogo>
  )
}

function EditarVariante({ p, v, cerrar }: { p: S['Producto']; v: S['Variante']; cerrar: () => void }) {
  const n = useNegocio()
  const envio = useCambiarProducto((body: S['VarianteCambios']) => datos(api.PATCH('/v1/variantes/{id}', { params: { ...h(n.id), path: { id: v.id } }, body })))
  return (
    <Dialogo titulo={`Editar ${v.valores.join(' · ') || p.nombre}`} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          const { valores, ...codigos } = leerVariante(e.currentTarget, p.atributos)
          envio.mutate({ ...codigos, ...(valores.some((x, i) => x !== v.valores[i]) && { valores }) }, { onSuccess: cerrar })
        }}
      >
        <CamposVariante atributos={p.atributos} valores={v.valores} codigos={v} />
        <Acciones envio={envio} texto="Guardar" cancelar={cerrar} />
      </form>
    </Dialogo>
  )
}

function Precio({ p, v, nombre, cerrar }: { p: S['Producto']; v: S['Variante']; nombre: string; cerrar: () => void }) {
  const n = useNegocio()
  const cliente = useQueryClient()
  const aca = v.sucursales.find((s) => s.sucursal_id === n.sucursal.id)
  const [precio, setPrecio] = useState(aca?.precio ? paraEditar(aca.precio) : '')
  const [todas, setTodas] = useState(false)
  const otras = n.rol === 'dueno' ? n.sucursales.filter((s) => s.id !== n.sucursal.id) : []
  const leido = leerMonto(precio)
  const envio = useCambio(n.id, (precios: S['PrecioNuevo'][]) => datos(api.PUT('/v1/precios', { params: h(n.id), body: { precios } })), [...CAMBIA, 'producto'])
  return (
    <Dialogo titulo={`Precio de ${nombre}`} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          const donde = [n.sucursal.id, ...(todas ? otras.map((s) => s.id) : [])]
          envio.mutate(
            donde.map((sucursal_id) => ({ sucursal_id, variante_id: v.id, precio: leido!, ...(sucursal_id === n.sucursal.id && aca?.precio && { anterior: aca.precio }) })),
            { onSuccess: cerrar, onError: () => cliente.invalidateQueries({ queryKey: ['producto', n.id, p.id] }) },
          )
        }}
      >
        <Campo etiqueta="Precio nuevo" ayuda={`Final, con IVA incluido.${aca?.precio ? ` Hoy está a ${pesos(aca.precio)}.` : ''}`}>
          <input className="campo" inputMode="decimal" required autoFocus placeholder="$" value={precio} onFocus={(e) => e.target.select()} onChange={(e) => setPrecio(e.target.value)} />
        </Campo>
        {otras.length > 0 && (
          <label className="opcion">
            <input type="checkbox" checked={todas} onChange={(e) => setTodas(e.target.checked)} />
            También en {otras.map((s) => s.nombre).join(', ')}
          </label>
        )}
        <Acciones envio={envio} texto="Guardar" cancelar={cerrar} listo={!!leido && !esCero(leido)} />
      </form>
    </Dialogo>
  )
}

function Minimo({ v, nombre, cerrar }: { v: S['Variante']; nombre: string; cerrar: () => void }) {
  const n = useNegocio()
  const [texto, setTexto] = useState(() => {
    const m = v.sucursales.find((s) => s.sucursal_id === n.sucursal.id)?.minimo
    return m ? cantidad(m).replace(/\./g, '') : ''
  })
  const envio = useCambiarProducto((minimo: string | null) =>
    datos(api.PUT('/v1/variantes/{id}/minimo', { params: { ...h(n.id), path: { id: v.id } }, body: { sucursal_id: n.sucursal.id, minimo } })),
  )
  const leido = leerCantidad(texto)
  return (
    <Dialogo titulo={`Mínimo de ${nombre}`} cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          envio.mutate(texto.trim() ? leido : null, { onSuccess: cerrar })
        }}
      >
        <Campo etiqueta={`Avisarme cuando en ${n.sucursal.nombre} queden`} ayuda="Aparece en Stock, marcado. Vacío es sin aviso.">
          <input className="campo" inputMode="decimal" autoFocus value={texto} onChange={(e) => setTexto(e.target.value)} />
        </Campo>
        <Acciones envio={envio} texto="Guardar" cancelar={cerrar} listo={!texto.trim() || !!leido} />
      </form>
    </Dialogo>
  )
}
