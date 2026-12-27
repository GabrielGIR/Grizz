import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useCambio, useCategorias } from '../api/consultas'
import { useCalmo } from '../componentes/calmo'
import { Estado } from '../componentes/Estado'
import { Acciones, Aviso, Campo, Dialogo } from '../componentes/Formulario'
import { fechaLarga, leerPorcentaje, MEDIOS, numero } from '../formato'
import type { Medio } from '../formato'
import { useHoy, useNegocio } from '../negocio'

// Promotions (RN-13): whoever sells chooses them at the counter, they never apply on their own.
// Their terms do not change once created, so an old sale can always explain its price.

export function Promociones() {
  const n = useNegocio()
  const donde = (p: S['Promocion']) => (p.sucursal_id ? (n.sucursales.find((s) => s.id === p.sucursal_id)?.nombre ?? 'Archivada') : 'Todas las sucursales')
  const hoy = useHoy()
  const [nueva, setNueva] = useState(false)
  const [archivadas, setArchivadas] = useState(false)
  const q = useQuery({
    queryKey: ['promociones', n.id, 'todas'],
    queryFn: () => datos(api.GET('/v1/promociones', { params: h(n.id) })),
  })
  const cambiar = useCambio(
    n.id,
    ({ id, ...body }: { id: string } & S['PromocionCambios']) => datos(api.PATCH('/v1/promociones/{id}', { params: { ...h(n.id), path: { id } }, body })),
    ['promociones'],
  )
  const visibles = q.data?.filter((p) => archivadas || !p.archivada) ?? []

  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <h1>Promociones</h1>
        {!n.soloLectura && (
          <button type="button" className="btn" onClick={() => setNueva(true)}>
            Crear una promoción
          </button>
        )}
      </header>
      <Aviso error={cambiar.error} />
      {q.isPending ? (
        <Estado tipo="cargando" />
      ) : !q.data ? (
        <Estado tipo="error" error={q.error} reintentar={() => q.refetch()} />
      ) : (
        <>
          {visibles.length === 0 ? (
            <Estado tipo="vacio" titulo="No hay promociones." texto="Un porcentaje menos, un 2x1 o un descuento por pagar en efectivo. Las eligen quienes venden, en cada venta." />
          ) : (
            <div className="bloque desplazable">
              <table className="tabla">
                <thead>
                  <tr>
                    <th scope="col">Promoción</th>
                    <th scope="col" className="ancha">Qué hace</th>
                    <th scope="col" className="ancha">Dónde</th>
                    <th scope="col" className="ancha">Hasta</th>
                    <th scope="col">
                      <span className="sr-only">Acciones</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {visibles.map((p) => (
                    <tr key={p.id}>
                      <th scope="row">
                        {p.nombre}
                        {!p.vigente && <span className="etiqueta etiqueta-neutra">{estado(p, hoy)}</span>}
                        <span className="nota sub angosta">
                          {terminos(p)}. {donde(p)}, hasta el {fechaLarga(p.hasta)}.
                        </span>
                      </th>
                      <td className="ancha">{terminos(p)}</td>
                      <td className="ancha sin-cortar">{donde(p)}</td>
                      <td className="ancha sin-cortar">{fechaLarga(p.hasta)}</td>
                      <td className="num">
                        {!n.soloLectura && (p.sucursal_id || n.rol === 'dueno') && (
                          <span className="etiquetas-acciones">
                            {!p.archivada && p.hasta >= hoy && (
                              <button type="button" className="link" disabled={cambiar.isPending} onClick={() => cambiar.mutate({ id: p.id, activa: !p.activa })}>
                                {p.activa ? 'Pausar' : 'Reanudar'}
                              </button>
                            )}
                            <button type="button" className="link" disabled={cambiar.isPending} onClick={() => cambiar.mutate({ id: p.id, archivada: !p.archivada })}>
                              {p.archivada ? 'Desarchivar' : 'Archivar'}
                            </button>
                          </span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {q.data.some((p) => p.archivada) && (
            <label className="opcion">
              <input type="checkbox" checked={archivadas} onChange={(e) => setArchivadas(e.target.checked)} />
              Mostrar las archivadas
            </label>
          )}
        </>
      )}
      {nueva && <PromocionNueva hoy={hoy} cerrar={() => setNueva(false)} />}
    </div>
  )
}

const estado = (p: S['Promocion'], hoy: string) => (p.archivada ? 'Archivada' : p.hasta < hoy ? 'Terminó' : p.activa ? `Empieza el ${fechaLarga(p.desde)}` : 'En pausa')

/** What it does, in a sentence. */
function terminos(p: S['Promocion']) {
  if (p.tipo === 'medio_pago') return `${numero(p.porcentaje ?? '0')} % menos pagando todo con ${p.medio_pago === 'mercado_pago' ? 'Mercado Pago' : MEDIOS[p.medio_pago as Medio].toLowerCase()}`
  if (p.tipo === 'porcentaje') return `${numero(p.porcentaje ?? '0')} % menos`
  return `Lleva ${p.lleva}, paga ${p.paga}. Gratis ${p.gratis === 'mayor_precio' ? 'las más caras' : 'las más baratas'}${p.combina_variantes ? '' : ', sin mezclar variantes'}`
}

type Elegidos = Map<string, string>

function PromocionNueva({ hoy, cerrar }: { hoy: string; cerrar: () => void }) {
  const n = useNegocio()
  const categorias = useCategorias(n.id)
  const [tipo, setTipo] = useState<S['TipoPromocion']>('porcentaje')
  const [porcentaje, setPorcentaje] = useState('')
  const [enCategorias, setEnCategorias] = useState<Elegidos>(new Map())
  const [enProductos, setEnProductos] = useState<Elegidos>(new Map())
  const envio = useCambio(n.id, (body: S['PromocionNueva']) => datos(api.POST('/v1/promociones', { params: h(n.id), body })), ['promociones'])
  const leido = leerPorcentaje(porcentaje)
  const conAlcance = tipo === 'medio_pago' || enCategorias.size + enProductos.size > 0

  return (
    <Dialogo titulo="Crear una promoción" cerrar={cerrar}>
      <form
        className="formulario"
        onSubmit={(e) => {
          e.preventDefault()
          const f = new FormData(e.currentTarget)
          const texto = (k: string) => String(f.get(k) ?? '')
          envio.mutate(
            {
              nombre: texto('nombre').trim(),
              tipo,
              sucursal_id: n.rol === 'dueno' ? texto('sucursal') || null : n.sucursal.id,
              desde: texto('desde'),
              hasta: texto('hasta'),
              ...(tipo === 'cantidad'
                ? { lleva: Number(texto('lleva')), paga: Number(texto('paga')), combina_variantes: f.has('combina'), gratis: texto('gratis') as S['UnidadesGratis'] }
                : { porcentaje: leido! }),
              ...(tipo === 'medio_pago' ? { medio_pago: texto('medio') as Medio } : { categoria_ids: [...enCategorias.keys()], producto_ids: [...enProductos.keys()] }),
            },
            { onSuccess: cerrar },
          )
        }}
      >
        <div role="group" aria-label="Tipo" className="seg">
          {(
            [
              ['porcentaje', 'Porcentaje'],
              ['cantidad', 'Lleva y paga'],
              ['medio_pago', 'Medio de pago'],
            ] as const
          ).map(([v, t]) => (
            <button key={v} type="button" aria-pressed={tipo === v} onClick={() => setTipo(v)}>
              {t}
            </button>
          ))}
        </div>
        <Campo etiqueta="Nombre" ayuda="Es el que ve quien vende, y sale en el comprobante.">
          <input className="campo" name="nombre" required maxLength={80} />
        </Campo>
        {tipo === 'cantidad' ? (
          <>
            <div className="campos">
              <Campo etiqueta="Lleva">
                <input className="campo" name="lleva" type="number" min={2} max={100} required defaultValue={2} />
              </Campo>
              <Campo etiqueta="Paga">
                <input className="campo" name="paga" type="number" min={1} max={99} required defaultValue={1} />
              </Campo>
            </div>
            <Campo etiqueta="Son gratis">
              <select name="gratis">
                <option value="menor_precio">Las más baratas</option>
                <option value="mayor_precio">Las más caras</option>
              </select>
            </Campo>
            <label className="opcion">
              <input type="checkbox" name="combina" defaultChecked />
              Se pueden mezclar talles, colores y productos distintos
            </label>
          </>
        ) : (
          <Campo etiqueta="Porcentaje de descuento">
            <input className="campo" inputMode="decimal" required placeholder="15" aria-invalid={(!!porcentaje && !leido) || undefined} value={porcentaje} onChange={(e) => setPorcentaje(e.target.value)} />
          </Campo>
        )}
        {tipo === 'medio_pago' ? (
          <Campo etiqueta="Pagando todo con" ayuda="Se aplica a toda la venta, menos a lo que ya tenga otro descuento.">
            <select name="medio">
              {(Object.keys(MEDIOS) as Medio[]).map((m) => (
                <option key={m} value={m}>
                  {MEDIOS[m]}
                </option>
              ))}
            </select>
          </Campo>
        ) : (
          <fieldset className="opciones">
            <legend className="campo-etiqueta">Se aplica a</legend>
            <Campo etiqueta="Una categoría entera">
              <select
                value=""
                onChange={(e) => {
                  const c = categorias.data?.find((x) => x.id === e.target.value)
                  if (c) setEnCategorias(new Map(enCategorias).set(c.id, c.nombre))
                }}
              >
                <option value="">Elegir…</option>
                {categorias.data?.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.nombre}
                  </option>
                ))}
              </select>
            </Campo>
            <BuscarProducto elegir={(id, nombre) => setEnProductos(new Map(enProductos).set(id, nombre))} />
            <Fichas elegidos={enCategorias} cambiar={setEnCategorias} />
            <Fichas elegidos={enProductos} cambiar={setEnProductos} />
          </fieldset>
        )}
        <div className="campos">
          <Campo etiqueta="Desde">
            <input className="campo" type="date" name="desde" required defaultValue={hoy} />
          </Campo>
          <Campo etiqueta="Hasta" ayuda="Después solo se puede acortar.">
            <input className="campo" type="date" name="hasta" required min={hoy} />
          </Campo>
        </div>
        {n.rol === 'dueno' && n.sucursales.length > 1 && (
          <Campo etiqueta="Sucursal">
            <select name="sucursal">
              <option value="">Todas</option>
              {n.sucursales.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.nombre}
                </option>
              ))}
            </select>
          </Campo>
        )}
        <Acciones envio={envio} texto="Crear" enviando="Creando…" cancelar={cerrar} listo={conAlcance && (tipo === 'cantidad' || !!leido)} />
      </form>
    </Dialogo>
  )
}

/** What was chosen, each with its way out. */
function Fichas({ elegidos, cambiar }: { elegidos: Elegidos; cambiar: (e: Elegidos) => void }) {
  if (elegidos.size === 0) return null
  return (
    <ul className="fichas">
      {[...elegidos].map(([id, nombre]) => (
        <li key={id}>
          {nombre}
          <button
            type="button"
            aria-label={`Quitar ${nombre}`}
            onClick={() => {
              const quedan = new Map(elegidos)
              quedan.delete(id)
              cambiar(quedan)
            }}
          >
            ×
          </button>
        </li>
      ))}
    </ul>
  )
}

/** A promotion takes whole products, not one of their variants. */
function BuscarProducto({ elegir }: { elegir: (id: string, nombre: string) => void }) {
  const n = useNegocio()
  const [texto, setTexto] = useState('')
  const buscar = useCalmo(texto.trim(), 150)
  const q = useQuery({
    queryKey: ['productos', n.id, 'elegir', n.sucursal.id, buscar],
    queryFn: () => datos(api.GET('/v1/productos', { params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, buscar, limite: 8 } } })),
    enabled: !!buscar,
  })
  return (
    <div className="buscar-variante">
      <Campo etiqueta="O productos sueltos">
        <input
          className="campo"
          type="search"
          autoComplete="off"
          placeholder="Nombre del producto"
          value={texto}
          onChange={(e) => setTexto(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
        />
      </Campo>
      {buscar && q.data && (
        <ul className="resultados">
          {q.data.items.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                onClick={() => {
                  elegir(p.id, p.nombre)
                  setTexto('')
                }}
              >
                <span className="resultado-nombre">{p.nombre}</span>
                <span className="resultado-meta">{p.categoria.nombre}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
