import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { KeyboardEvent, RefObject } from 'react'
import { Link } from 'react-router'
import { ErrorApi } from '../api/cliente'
import type { S } from '../api/cliente'
import { consultaVariantes, usePromociones, useRegistrarVenta, useVariantes, useVistaPrevia } from '../api/consultas'
import { describir } from '../componentes/BuscarVariante'
import { useCalmo } from '../componentes/calmo'
import { Estado, mensaje } from '../componentes/Estado'
import { cantidad, esCero, esNegativo, leerCantidad, leerMonto, MEDIOS, paraEditar, pesos, sumar, uuidv7 } from '../formato'
import type { Medio } from '../formato'
import { puede, useNegocio } from '../negocio'

// The counter (CU-12): find, add, choose promotions, take one or more payments, charge.
// Every total on this screen comes from the server's preview (ADR-0015); the screen only collects what was typed.

type Linea = { clave: string; variante: S['VarianteVenta']; cantidad: string; precio?: string; promocion?: string }
type Pago = { clave: string; medio: Medio; monto: string }

/** The line's quantity as the API takes it, or null: a product sold by the unit takes whole numbers only. */
const cantidadDe = (l: Linea) => {
  const c = leerCantidad(l.cantidad)
  return c && (l.variante.unidad !== 'unidad' || !c.includes('.')) ? c : null
}
/** It has a price and something left to sell. */
const vendible = (v: S['VarianteVenta']) => v.precio !== null && Number(v.stock) > 0

/** A payment's amount, or null: empty, typed badly or zero. */
const montoDe = (p: Pago) => {
  const m = leerMonto(p.monto)
  return m && !esCero(m) ? m : null
}

export function Vender() {
  const n = useNegocio()
  const [id, setId] = useState(uuidv7)
  const [lineas, setLineas] = useState<Linea[]>([])
  const [pagos, setPagos] = useState<Pago[]>([])
  const [promoMedio, setPromoMedio] = useState<string>('')
  const [hecha, setHecha] = useState<S['Venta'] | null>(null)
  const registrar = useRegistrarVenta(n.id)
  const promos = usePromociones(n.id, n.sucursal.id)
  const buscador = useRef<HTMLInputElement>(null)

  // What the server is asked: only what was typed well. A field typed badly is marked and left out until fixed.
  const borrador: S['BorradorVenta'] = useMemo(
    () => ({
      sucursal_id: n.sucursal.id,
      lineas: lineas.flatMap((l) => {
        const c = cantidadDe(l)
        const precio = l.precio !== undefined ? leerMonto(l.precio) : undefined
        if (!c || precio === null) return []
        return [{ variante_id: l.variante.id, cantidad: c, ...(precio ? { precio_manual: precio } : l.promocion ? { promocion_id: l.promocion } : {}) }]
      }),
      pagos: pagos.flatMap((p) => {
        const m = montoDe(p)
        return m ? [{ medio: p.medio, monto: m }] : []
      }),
      ...(promoMedio ? { promocion_medio_id: promoMedio } : {}),
    }),
    [lineas, pagos, promoMedio, n.sucursal.id],
  )
  // Which preview line answers each line on screen: lines typed badly are not in the request.
  const posicion = useMemo(() => {
    let k = 0
    return lineas.map((l) => (cantidadDe(l) && (l.precio === undefined || leerMonto(l.precio)) ? k++ : -1))
  }, [lineas])
  const pedido = useCalmo(borrador)
  const previa = useVistaPrevia(n.id, pedido)
  const vista = previa.data && lineas.length ? previa.data : undefined
  // The preview answers what is on screen only once it caught up with the last keystroke.
  const quieto = JSON.stringify(pedido) === JSON.stringify(borrador)
  const aldia = !!vista && !previa.isPlaceholderData && !previa.isFetching && quieto
  // A preview the server refused (a rule the screen did not catch) is said, not left "calculating".
  const rechazo = lineas.length > 0 && quieto && previa.isError && !previa.isFetching ? mensaje(previa.error) : null

  // A new branch is another counter: what was on it does not carry over.
  const sucursal = n.sucursal.id
  const [sucursalPrevia, setSucursalPrevia] = useState(sucursal)
  if (sucursal !== sucursalPrevia) {
    setSucursalPrevia(sucursal)
    setLineas([])
    setPagos([])
  }

  function agregar(v: S['VarianteVenta']) {
    setLineas((ls) => {
      const ya = ls.find((l) => l.variante.id === v.id)
      if (ya && v.unidad === 'unidad') {
        const c = Number(leerCantidad(ya.cantidad) ?? '0') + 1
        return ls.map((l) => (l === ya ? { ...l, cantidad: String(c) } : l))
      }
      return [...ls, { clave: uuidv7(), variante: v, cantidad: '1' }]
    })
    buscador.current?.focus()
  }

  const cambiarLinea = (clave: string, cambio: Partial<Linea>) => setLineas((ls) => ls.map((l) => (l.clave === clave ? { ...l, ...cambio } : l)))
  const quitarLinea = (clave: string) => setLineas((ls) => ls.filter((l) => l.clave !== clave))

  // A new payment takes what is still missing: the whole total if it is the first. It waits for the preview to catch up
  // with the last keystroke, so a payment typed a moment before is already counted.
  const [completar, setCompletar] = useState<string | null>(null)
  if (completar && aldia && vista) {
    setCompletar(null)
    const resto = !esNegativo(vista.falta) && !esCero(vista.falta) ? paraEditar(vista.falta) : ''
    setPagos((ps) => ps.map((p) => (p.clave === completar ? { ...p, monto: resto } : p)))
  }

  function agregarPago(medio: Medio) {
    const clave = uuidv7()
    setPagos((ps) => [...ps, { clave, medio, monto: '' }])
    setCompletar(clave)
  }
  const cambiarPago = (clave: string, monto: string) => {
    if (clave === completar) setCompletar(null)
    setPagos((ps) => ps.map((p) => (p.clave === clave ? { ...p, monto } : p)))
  }
  const quitarPago = (clave: string) => setPagos((ps) => ps.filter((p) => p.clave !== clave))

  function nueva() {
    setId(uuidv7())
    setLineas([])
    setPagos([])
    setPromoMedio('')
    setCompletar(null)
    setHecha(null)
    registrar.reset()
    setTimeout(() => buscador.current?.focus())
  }

  // Why charging is not possible yet, in words; null when it is.
  const motivo = (() => {
    if (!lineas.length) return 'Agregá al menos un producto.'
    if (borrador.lineas.length < lineas.length) return 'Revisá las cantidades y los precios marcados.'
    if (rechazo) return rechazo
    if (!aldia || !vista) return 'Calculando…'
    if (vista.lineas.some((l) => !l.alcanza)) return 'Hay productos sin stock suficiente en esta sucursal.'
    if (vista.lineas.some((l) => l.promocion_incompleta)) return 'Faltan unidades para completar una promoción.'
    if (!borrador.pagos.length) return 'Elegí cómo paga.'
    if (borrador.pagos.length < pagos.length) return 'Revisá los montos de los pagos.'
    if (promoMedio && !vista.promocion_medio_aplica) return 'La promoción por medio de pago no corresponde a estos pagos.'
    if (esNegativo(vista.falta)) return `Los pagos suman ${pesos(vista.falta.slice(1))} de más.`
    if (!esCero(vista.falta)) return `Faltan ${pesos(vista.falta)}.`
    return null
  })()

  function cobrar() {
    if (motivo || !vista) return
    registrar.registrar({ ...borrador, id, total: vista.total }, setHecha)
  }

  if (hecha) return <Hecha venta={hecha} nueva={nueva} />

  // RN-28: a lapsed account reads and exports, but does not sell. The API refuses even the preview (402), so no counter.
  if (n.soloLectura)
    return (
      <div className="pagina vender">
        <header className="pagina-cabeza">
          <h1>Vender</h1>
          <p className="nota">Sucursal {n.sucursal.nombre}</p>
        </header>
        <Estado
          tipo="vacio"
          titulo="La cuenta está en solo lectura: no se pueden cargar ventas."
          texto={n.rol === 'dueno' ? 'Elegí un plan para volver a vender. Tus números y tus ventas siguen a la vista.' : 'Cuando el dueño elija un plan, vas a poder vender de nuevo.'}
        />
      </div>
    )

  const error = registrar.error
  const conProblema = error instanceof ErrorApi ? error.variante : undefined

  return (
    <div className="pagina vender">
      <header className="pagina-cabeza">
        <h1>Vender</h1>
        <p className="nota">Sucursal {n.sucursal.nombre}</p>
      </header>
      <div className="vender-cuerpo">
        <Buscador key={n.sucursal.id} negocio={n.id} sucursal={n.sucursal.id} entrada={buscador} agregar={agregar} />

        <section className="ticket" aria-labelledby="t-ticket">
          <h2 id="t-ticket" className="sr-only">
            Venta
          </h2>
          {lineas.length === 0 ? (
            <p className="ticket-vacio">Buscá un producto o escaneá su código para empezar.</p>
          ) : (
            <ul className="lineas">
              {lineas.map((l, i) => (
                <LineaVenta
                  key={l.clave}
                  linea={l}
                  calculada={aldia && posicion[i] >= 0 ? vista?.lineas[posicion[i]] : undefined}
                  rol={n.rol}
                  marcada={conProblema === l.variante.id}
                  cambiar={(c) => cambiarLinea(l.clave, c)}
                  quitar={() => quitarLinea(l.clave)}
                />
              ))}
            </ul>
          )}

          <Pagos
            promos={promos.data ?? []}
            pagos={pagos}
            vista={vista}
            promoMedio={promoMedio}
            elegirPromo={setPromoMedio}
            agregar={agregarPago}
            cambiar={cambiarPago}
            quitar={quitarPago}
          />

          <dl className="totales" aria-live="polite" data-calculando={(!aldia && lineas.length > 0) || undefined}>
            {vista && !esCero(vista.descuento_medio_pago) && (
              <>
                <div>
                  <dt>Subtotal</dt>
                  <dd>{pesos(vista.subtotal)}</dd>
                </div>
                <div>
                  <dt>Promoción por medio de pago</dt>
                  <dd>−{pesos(vista.descuento_medio_pago)}</dd>
                </div>
              </>
            )}
            <div className="total">
              <dt>Total</dt>
              <dd>{vista ? pesos(vista.total) : '$0'}</dd>
            </div>
          </dl>

          {error && (
            <p className="error" role="alert">
              {mensaje(error)}
            </p>
          )}
          <button type="button" className="btn btn-cobrar" aria-disabled={!!motivo || registrar.isPending} onClick={cobrar}>
            {registrar.isPending ? 'Cobrando…' : vista && !motivo ? `Cobrar ${pesos(vista.total)}` : 'Cobrar'}
          </button>
          {motivo && lineas.length > 0 && <p className="nota motivo">{motivo}</p>}
        </section>
      </div>
    </div>
  )
}

function Buscador({
  negocio,
  sucursal,
  entrada,
  agregar,
}: {
  negocio: string
  sucursal: string
  entrada: RefObject<HTMLInputElement | null>
  agregar: (v: S['VarianteVenta']) => void
}) {
  const [texto, setTexto] = useState('')
  const buscar = useCalmo(texto.trim(), 150)
  const q = useVariantes(negocio, sucursal, buscar)
  const items = q.data ?? []
  const lista = useRef<HTMLUListElement>(null)
  const cliente = useQueryClient()

  function elegir(v: S['VarianteVenta']) {
    if (!vendible(v)) return
    agregar(v)
    setTexto('')
  }

  function teclas(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      lista.current?.querySelector<HTMLButtonElement>('button:not([disabled])')?.focus()
    }
    if (e.key === 'Enter') {
      e.preventDefault()
      void alEnter(texto.trim())
    }
  }

  // A scanner types the code and Enter faster than the search waits: an exact code (barcode or SKU) adds at once,
  // otherwise the only result does. If the list on screen is not this text's yet, it asks the server first.
  async function alEnter(t: string) {
    if (!t) return
    const exacta = (vs: S['VarianteVenta'][]) => vs.find((v) => v.codigo_barras === t || v.sku?.toLowerCase() === t.toLowerCase())
    const visible = exacta(items)
    if (visible) return elegir(visible)
    const alDia = buscar === t && !q.isPlaceholderData && !q.isFetching
    let vs = items
    if (!alDia) {
      try {
        vs = await cliente.fetchQuery(consultaVariantes(negocio, sucursal, t))
      } catch {
        return // The list shows the error once the search catches up.
      }
    }
    const v = exacta(vs) ?? (vs.length === 1 ? vs[0] : undefined)
    if (v && vendible(v)) {
      agregar(v)
      setTexto((ahora) => (ahora.trim() === t ? '' : ahora))
    }
  }

  function moverse(e: KeyboardEvent<HTMLUListElement>) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const botones = [...(lista.current?.querySelectorAll<HTMLButtonElement>('button:not([disabled])') ?? [])]
    const i = botones.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'ArrowUp' && i <= 0) entrada.current?.focus()
    else botones[Math.min(botones.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1))]?.focus()
  }

  return (
    <section className="buscador">
      <label htmlFor="buscar" className="campo-etiqueta">
        Producto
      </label>
      <input
        ref={entrada}
        id="buscar"
        type="search"
        className="campo buscar"
        placeholder="Nombre, SKU o código de barras"
        autoComplete="off"
        autoFocus
        value={texto}
        onChange={(e) => setTexto(e.target.value)}
        onKeyDown={teclas}
        aria-describedby="buscar-ayuda"
      />
      <p id="buscar-ayuda" className="nota">
        {buscar ? (q.isFetching ? 'Buscando…' : `${items.length === 0 ? 'Nada coincide con' : 'Resultados para'} «${buscar}».`) : 'Los más vendidos.'} Enter agrega, las flechas recorren.
      </p>
      {q.isError ? (
        <p className="error">{mensaje(q.error)}</p>
      ) : (
        <ul className="resultados" ref={lista} onKeyDown={moverse} data-actualizando={q.isPlaceholderData || undefined}>
          {items.map((v) => {
            return (
              <li key={v.id}>
                <button type="button" disabled={!vendible(v)} onClick={() => elegir(v)}>
                  <span className="resultado-nombre">{describir(v)}</span>
                  <span className="resultado-precio">{v.precio ? pesos(v.precio) : 'Sin precio'}</span>
                  <span className="resultado-meta">
                    {v.sku && `${v.sku} · `}
                    {Number(v.stock) <= 0 ? 'Sin stock' : `${cantidad(v.stock)} en stock`}
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

function LineaVenta({
  linea: l,
  calculada: c,
  rol,
  marcada,
  cambiar,
  quitar,
}: {
  linea: Linea
  calculada?: S['VistaPrevia']['lineas'][number]
  rol: S['Rol']
  marcada: boolean
  cambiar: (c: Partial<Linea>) => void
  quitar: () => void
}) {
  const n = useNegocio()
  const promos = usePromociones(n.id, n.sucursal.id)
  const nombre = describir(l.variante)
  const cantidadMal = !cantidadDe(l)
  const precioMal = l.precio !== undefined && !leerMonto(l.precio)
  const porUnidad = l.variante.unidad === 'unidad'
  const mover = (d: number) => cambiar({ cantidad: String(Math.max(1, Number(leerCantidad(l.cantidad) ?? '1') + d)) })
  const opciones = (c?.promociones ?? []).map((id) => promos.data?.find((p) => p.id === id)).filter((p) => !!p)
  const idBase = 'l-' + l.clave

  return (
    <li className="linea" data-marcada={marcada || (c && !c.alcanza) || undefined}>
      <div className="linea-cabeza">
        <p className="linea-nombre" id={idBase}>
          {nombre}
        </p>
        <button type="button" className="btn-icono" aria-label={`Quitar ${nombre}`} onClick={quitar}>
          ×
        </button>
      </div>
      <div className="linea-campos">
        <div className="cantidad" role="group" aria-labelledby={idBase}>
          {porUnidad && (
            <button type="button" className="btn-icono" aria-label="Uno menos" onClick={() => mover(-1)} disabled={l.cantidad === '1'}>
              −
            </button>
          )}
          <input
            className="campo"
            inputMode={porUnidad ? 'numeric' : 'decimal'}
            aria-label={`Cantidad de ${nombre}`}
            aria-invalid={cantidadMal || undefined}
            value={l.cantidad}
            onChange={(e) => cambiar({ cantidad: e.target.value })}
          />
          {porUnidad && (
            <button type="button" className="btn-icono" aria-label="Uno más" onClick={() => mover(1)}>
              +
            </button>
          )}
        </div>

        {l.precio !== undefined ? (
          <label className="precio-manual">
            <span className="sr-only">Precio de {nombre}</span>
            <span aria-hidden="true">$</span>
            <input
              className="campo"
              inputMode="decimal"
              aria-invalid={precioMal || undefined}
              value={l.precio}
              onChange={(e) => cambiar({ precio: e.target.value })}
              autoFocus
            />
            <button type="button" className="link" onClick={() => cambiar({ precio: undefined })}>
              Precio de lista
            </button>
          </label>
        ) : (
          <p className="linea-precio">
            {c && c.precio_cobrado !== c.precio_lista && <s>{pesos(c.precio_lista)}</s>} {pesos(c?.precio_cobrado ?? l.variante.precio ?? '0')} c/u
            {puede.gestionar(rol) && (
              <button type="button" className="link" onClick={() => cambiar({ precio: paraEditar(l.variante.precio ?? '0'), promocion: undefined })}>
                Cambiar
              </button>
            )}
          </p>
        )}

        <p className="linea-total">{c ? pesos(c.importe) : '…'}</p>
      </div>

      {l.precio === undefined && opciones.length > 0 && (
        <label className="linea-promo">
          <span>Promoción</span>
          <select value={l.promocion ?? ''} onChange={(e) => cambiar({ promocion: e.target.value || undefined })}>
            <option value="">Ninguna</option>
            {opciones.map((p) => (
              <option key={p.id} value={p.id}>
                {p.nombre}
              </option>
            ))}
          </select>
        </label>
      )}
      {(cantidadMal || precioMal) && <p className="error">{cantidadMal ? (porUnidad ? 'La cantidad va en unidades enteras.' : 'La cantidad no es válida.') : 'El precio no es válido.'}</p>}
      {c?.promocion_incompleta && <p className="error">Faltan unidades para esta promoción: agregá las que faltan o sacala.</p>}
      {c && !c.alcanza && (
        <p className="error">
          No alcanza: {c.stock === '1' ? 'queda 1' : `quedan ${cantidad(c.stock)}`} en esta sucursal.
        </p>
      )}
    </li>
  )
}

function Pagos({
  promos,
  pagos,
  vista,
  promoMedio,
  elegirPromo,
  agregar,
  cambiar,
  quitar,
}: {
  promos: S['Promocion'][]
  pagos: Pago[]
  vista?: S['VistaPrevia']
  promoMedio: string
  elegirPromo: (id: string) => void
  agregar: (m: Medio) => void
  cambiar: (clave: string, monto: string) => void
  quitar: (clave: string) => void
}) {
  const deMedio = (vista?.promociones_medio ?? []).map((id) => promos.find((p) => p.id === id)).filter((p) => !!p)
  const elegida = deMedio.find((p) => p.id === promoMedio)
  return (
    <fieldset className="pagos">
      <legend>Cómo paga</legend>
      <div className="medios">
        {(Object.keys(MEDIOS) as Medio[]).map((m) => (
          <button key={m} type="button" className="btn btn-sec btn-chico" onClick={() => agregar(m)} disabled={pagos.some((p) => p.medio === m)}>
            {MEDIOS[m]}
          </button>
        ))}
      </div>
      {pagos.length > 0 && (
        <ul className="pagos-lista">
          {pagos.map((p) => (
            <li key={p.clave}>
              <label>
                <span>{MEDIOS[p.medio]}</span>
                <span className="con-signo">
                  <span aria-hidden="true">$</span>
                  <input
                    className="campo"
                    inputMode="decimal"
                    value={p.monto}
                    aria-invalid={(p.monto !== '' && !montoDe(p)) || undefined}
                    onChange={(e) => cambiar(p.clave, e.target.value)}
                  />
                </span>
              </label>
              <button type="button" className="btn-icono" aria-label={`Quitar ${MEDIOS[p.medio]}`} onClick={() => quitar(p.clave)}>
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      {vista && pagos.length > 0 && !esCero(vista.falta) && !esNegativo(vista.falta) && (
        <p className="nota">
          Faltan {pesos(vista.falta)}.{' '}
          <button
            type="button"
            className="link"
            onClick={() => {
              const ultimo = pagos.at(-1)!
              cambiar(ultimo.clave, paraEditar(sumar(leerMonto(ultimo.monto) ?? '0', vista.falta)))
            }}
          >
            Sumarlo a {MEDIOS[pagos.at(-1)!.medio]}
          </button>
        </p>
      )}
      {deMedio.length > 0 && (
        <label className="promo-medio">
          <span>Promoción por medio de pago</span>
          <select value={promoMedio} onChange={(e) => elegirPromo(e.target.value)}>
            <option value="">Ninguna</option>
            {deMedio.map((p) => (
              <option key={p.id} value={p.id}>
                {p.nombre}
              </option>
            ))}
          </select>
          {elegida && vista && !vista.promocion_medio_aplica && (
            <span className="error">Aplica solo si se paga todo con {MEDIOS[elegida.medio_pago as Medio]}.</span>
          )}
        </label>
      )}
    </fieldset>
  )
}

function Hecha({ venta, nueva }: { venta: S['Venta']; nueva: () => void }) {
  const boton = useRef<HTMLButtonElement>(null)
  useEffect(() => boton.current?.focus(), [])
  return (
    <div className="pagina">
      <section className="hecha" role="status">
        <p className="nota">Venta {venta.numero}</p>
        <h1>Cobraste {pesos(venta.total)}</h1>
        <p>
          {venta.pagos.map((p) => `${MEDIOS[p.medio as Medio]} ${pesos(p.monto)}`).join(' · ')}
          {venta.promocion_medio && ` · ${venta.promocion_medio}`}
        </p>
        <div className="acciones">
          <button ref={boton} type="button" className="btn" onClick={nueva}>
            Nueva venta
          </button>
          <Link className="btn btn-sec" to={`/ventas/${venta.id}/comprobante`}>
            Ver el comprobante
          </Link>
        </div>
      </section>
    </div>
  )
}
