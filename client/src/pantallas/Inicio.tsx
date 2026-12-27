import { useMemo, useState } from 'react'
import type { CSSProperties, ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, datos, h } from '../api/cliente'
import type { S } from '../api/cliente'
import { useDashboard, usePaginas } from '../api/consultas'
import { Estado } from '../componentes/Estado'
import { Barras } from '../componentes/Graficos'
import { GRIZZLY, masa, POLAR, reparto } from '../componentes/habitat'
import { Dibujo, Huellas } from '../componentes/Dibujos'
import { esCero, esNegativo, fechaLarga, MEDIOS, mayuscula, mesCorto, montoEntero, nombreMes, porcentaje, sumarMes, variacion } from '../formato'
import type { Expresado, Medio } from '../formato'
import { useNegocio } from '../negocio'
import { useTema, useVista } from '../tema'

// The owner's month (CU-18): what was sold, what it cost, what was spent, and what is left, product by product.
// The drawing is the chart: what shows above the line is the profit, what is under it is what the sales had to pay.

const UNIDADES: { valor: Expresado; texto: string }[] = [
  { valor: 'pesos', texto: 'Pesos' },
  { valor: 'reales', texto: 'Sin inflación' },
  { valor: 'oficial', texto: 'Dólar oficial' },
  { valor: 'blue', texto: 'Dólar blue' },
]

/** For display only: how much a changed against b, as "8.0". Money itself is never added up here. */
function cambio(a: string, b: string): string | null {
  const [x, y] = [Number(a), Number(b)]
  if (!y) return null
  return (((x - y) / Math.abs(y)) * 100).toFixed(1)
}

export function Inicio() {
  const n = useNegocio()
  const [busqueda, setBusqueda] = useSearchParams()
  // No month in the address is the current one, which the server decides in the business's time zone (RN-03).
  const pedidoMes = busqueda.get('mes') ?? ''
  const mes = /^\d{4}-(0[1-9]|1[0-2])$/.test(pedidoMes) ? pedidoMes : undefined
  const conPro = n.tiene('ajuste_inflacion')
  const pedido = (busqueda.get('en') ?? 'pesos') as Expresado
  const expresado = conPro && UNIDADES.some((u) => u.valor === pedido) ? pedido : 'pesos'
  const ir = (cambios: Record<string, string>) =>
    setBusqueda(
      (b) => Object.fromEntries(Object.entries({ ...Object.fromEntries(b), ...cambios }).filter(([, v]) => v)),
      { replace: true },
    )

  const [vista] = useVista()
  const q = useDashboard(n.id, mes, expresado)

  if (q.isPending) return <Estado tipo="cargando" texto="Calculando el mes…" />
  // A month with no data is not fixed by asking again: back to the current one.
  if (!q.data) return <Estado tipo="error" error={q.error} reintentar={() => (mes ? ir({ mes: '' }) : q.refetch())} />
  const d = q.data
  // While the next month loads, the previous stays dimmed but the control already names the one asked for.
  const visto = mes ?? d.mes
  // A business that sold and spent nothing yet has no numbers to look at: it is told how to get them.
  const r = d.resumen
  if (d.en_curso && d.mes === d.primer_mes && esCero(r.ventas) && esCero(r.gastos) && !n.soloLectura) return <Primeros />
  const primero = d.mes <= d.primer_mes

  const [mejor] = porMargen(d)
  const masVendido = d.por_producto.reduce((m, p) => (Number(p.ventas) > Number(m?.ventas ?? 0) ? p : m), undefined as S['FilaMargen'] | undefined)

  return (
    <div className="inicio tablero" data-actualizando={q.isPlaceholderData || undefined}>
      <Mes d={d}>
        <div className="mes" role="group" aria-label="Mes">
          <button type="button" className="btn-icono" disabled={primero || q.isPlaceholderData} onClick={() => ir({ mes: sumarMes(d.mes, -1) })} aria-label="Mes anterior">
            ←
          </button>
          <h1 aria-live="polite">
            {mayuscula(nombreMes(visto))} {visto.slice(0, 4)}
          </h1>
          <button type="button" className="btn-icono" disabled={d.en_curso || q.isPlaceholderData} onClick={() => ir({ mes: sumarMes(d.mes, 1) })} aria-label="Mes siguiente">
            →
          </button>
        </div>
        <div className="unidad">
          <div role="group" aria-label="Mostrar los montos en" className="seg">
            {UNIDADES.map((u) => (
              <button
                key={u.valor}
                type="button"
                aria-pressed={expresado === u.valor}
                disabled={!conPro && u.valor !== 'pesos'}
                onClick={() => ir({ en: u.valor })}
              >
                {u.texto}
              </button>
            ))}
          </div>
          {!conPro && <p className="nota">La ganancia sin inflación y en dólares es de Pro.</p>}
        </div>
      </Mes>

      <section className="hoy" aria-labelledby="t-hoy">
        <h2 id="t-hoy">{d.en_curso ? 'Para mirar hoy' : 'Para tener en cuenta'}</h2>
        <ul>
          {d.en_curso && n.tiene('alertas_stock') && <Faltantes />}
          {d.expresado === 'reales' && d.ipc.pendiente && (
            <li>
              <h3>Falta el IPC de {nombreMes(d.mes)}</h3>
              <p>
                El INDEC todavía no lo publicó: este mes queda en pesos de {nombreMes(d.mes)}
                {d.ipc.base && `, y los anteriores, en pesos de ${nombreMes(d.ipc.base)}`}.
              </p>
            </li>
          )}
          {d.sin_cotizacion && (
            <li>
              <h3>Falta la cotización de algunos días</h3>
              <p>Lo de esos días no está sumado.</p>
            </li>
          )}
        </ul>
      </section>

      {vista === 'simple' ? <Meses d={d} /> : <Camino d={d} />}

      <div className="detalle">
        <div>
          {d.por_categoria.length > 0 && (
            <section aria-labelledby="t-categorias">
              <h2 id="t-categorias">{mejor?.margen && d.por_categoria.length > 1 ? `${mejor.nombre} es lo que más rinde` : 'Margen por categoría'}</h2>
              <Barras
                titulo="Margen bruto por categoría"
                sobre={100}
                filas={porMargen(d).map((c) => ({
                  clave: c.id,
                  nombre: c.nombre,
                  valor: Number(c.margen ?? 0),
                  texto: c.margen ? porcentaje(c.margen) : 'Sin ventas',
                  detalle: `Vendido ${montoEntero(c.ventas, d.expresado)}, costo ${montoEntero(c.costo, d.expresado)}`,
                  destacada: c === mejor,
                }))}
                pie={<p className="nota">Lo que queda de cada venta después de pagar la mercadería, antes de los gastos.</p>}
              />
            </section>
          )}
          {d.por_medio.length > 0 && (
            <section aria-labelledby="t-medios">
              <h2 id="t-medios">Ventas por medio de pago</h2>
              <Barras
                titulo="Ventas por medio de pago"
                filas={d.por_medio.map((m) => ({
                  clave: m.medio,
                  nombre: MEDIOS[m.medio as Medio],
                  valor: Number(m.monto),
                  texto: montoEntero(m.monto, d.expresado),
                }))}
              />
            </section>
          )}
        </div>
        <section aria-labelledby="t-productos">
          <h2 id="t-productos">{masVendido ? `${masVendido.nombre} es lo que más vendiste` : 'Margen por producto'}</h2>
          {d.por_producto.length > 0 ? <TablaProductos d={d} /> : <p className="nota">Todavía no hay ventas este mes.</p>}
        </section>
      </div>
    </div>
  )
}

/** Best margin first: the ranking is what the owner reads; one with no sales goes last. */
const porMargen = (d: S['Dashboard']) => [...d.por_categoria].sort((a, b) => Number(b.margen ?? -Infinity) - Number(a.margen ?? -Infinity))

/** The first steps, in the order they are needed: without a cost there is no profit to show. */
function Primeros() {
  const n = useNegocio()
  const pasos = [
    { titulo: 'Cargá tus productos', texto: 'De a uno, o todos juntos desde una planilla con su precio, su costo y cuántos tenés.', a: '/productos/nuevo', boton: 'Crear un producto', otro: { a: '/productos/importar', boton: 'Importar una planilla' } },
    { titulo: 'Registrá lo que comprás', texto: 'Al cargar una compra sube el stock, y Grizz sabe cuánto te cuesta cada producto. Si importaste la planilla, ya está.', a: '/compras/nueva', boton: 'Cargar una compra' },
    { titulo: 'Vendé', texto: 'Con el lector o buscando por nombre. Cada venta baja el stock y suma a la ganancia del mes.', a: '/vender', boton: 'Vender' },
    { titulo: 'Anotá los gastos', texto: 'Alquiler, sueldos, luz, impuestos. Con eso, la ganancia que ves es la de verdad.', a: '/gastos', boton: 'Cargar los gastos' },
  ]
  return (
    <div className="pagina">
      <header className="pagina-cabeza">
        <div>
          <h1>{n.nombre}</h1>
          <p className="nota">Acá vas a ver cuánto ganás cada mes. Para empezar:</p>
        </div>
      </header>
      <ol className="pasos">
        {pasos.map((p, i) => (
          <li key={p.a}>
            <div>
              <h2>
                {i + 1}. {p.titulo}
              </h2>
              <p className="nota">{p.texto}</p>
            </div>
            <div className="acciones">
              <Link className={i === 0 ? 'btn' : 'btn btn-sec'} to={p.a}>
                {p.boton}
              </Link>
              {p.otro && (
                <Link className="btn btn-sec" to={p.otro.a}>
                  {p.otro.boton}
                </Link>
              )}
            </div>
          </li>
        ))}
      </ol>
    </div>
  )
}

/** The unit of the amounts. A month without its CPI yet stays in its own pesos (RN-21); the series is in the base month's. */
function unidad(d: S['Dashboard'], { serie = false } = {}) {
  if (d.expresado === 'reales') return `en pesos de ${nombreMes((!d.ipc.pendiente || serie) && d.ipc.base ? d.ipc.base : d.mes)}`
  if (d.expresado === 'oficial') return 'en dólares al oficial'
  if (d.expresado === 'blue') return 'en dólares al blue'
  return 'en pesos'
}

/** The month's number over the line, what it had to pay under it, and the drawing that splits the same way. */
function Mes({ d, children }: { d: S['Dashboard']; children: ReactNode }) {
  const [tema] = useTema()
  const [vista] = useVista()
  const simple = vista === 'simple'
  const r = d.resumen
  const polar = tema === 'claro'
  const partes = reparto(r)
  const m = masa(polar ? POLAR : GRIZZLY, partes)
  const perdida = esNegativo(r.ganancia)
  const linea = polar ? 'sobre el agua' : 'sobre el bosque'
  const tanto = (v: number) => porcentaje((v * 100).toFixed(1))
  // Where each amount goes, from the line down: level with its part of the drawing while they do not touch each other.
  const yGastos = Math.max(m.corte / 2, 44)
  const yCosto = Math.max(Math.min(m.corte + (m.fondo - m.corte) * 0.42, m.fondo - 132), yGastos + 112)
  const fondo = Math.round(Math.max(m.fondo + (polar ? 60 : 0), yCosto + 132))
  const contra = (k: 'ventas' | 'costo' | 'gastos' | 'ganancia') => {
    const c = !d.en_curso && d.anterior ? cambio(r[k], d.anterior[k]) : null
    return c && `${variacion(c).replace(' ', '\u00a0')} frente a ${mesCorto(sumarMes(d.mes, -1))}`
  }
  const cifra = montoEntero(r.ganancia, d.expresado)
  const costos = [
    { k: 'gastos' as const, nombre: 'gastos', y: yGastos, borde: yGastos < m.corte ? m.borde(yGastos) : null },
    { k: 'costo' as const, nombre: 'mercadería', y: yCosto, borde: m.borde(yCosto) },
  ]
  const cambioVentas = contra('ventas')
  const cambioGanancia = contra('ganancia')

  return (
    <section className="habitat" aria-labelledby="t-ganancia" style={{ '--fondo': `${fondo}px` } as CSSProperties}>
      <div className="habitat-cabeza">{children}</div>
      <div className="habitat-cifra">
        <h2 id="t-ganancia" className="cifra-etiqueta">
          Ganancia de {nombreMes(d.mes)}
          {d.expresado !== 'pesos' && `, ${unidad(d)}`}
        </h2>
        <p className="cifra-detalle">
          {perdida
            ? 'Los costos y los gastos superaron a las ventas.'
            : r.margen
              ? `Es el ${porcentaje(r.margen)} de lo que vendiste${d.en_curso ? ` hasta el ${fechaLarga(d.hasta)}` : ''}.`
              : 'Todavía no hay ventas este mes.'}
          {!perdida && cambioGanancia && ` ${cambioGanancia}.`}
          {d.en_curso && ' Lo comparás con el mes anterior cuando cierre.'}
        </p>
        <p className="cifra" data-negativa={perdida || undefined} style={{ '--largo': cifra.length } as CSSProperties}>
          {cifra}
        </p>
      </div>
      {!simple && (
        <Dibujo
          m={m}
          fondo={fondo}
          titulo={
            perdida
              ? `No asoma nada ${linea}: este mes perdiste plata.`
              : `De lo que vendiste, el ${tanto(partes.ganancia)} asoma ${linea}: es tu ganancia. Los gastos son el ${tanto(partes.gastos)} y la mercadería, el ${tanto(partes.costo)}.`
          }
        />
      )}
      <div className="habitat-costos">
        <ul>
          {costos.map(({ k, nombre, y, borde }) => {
            const c = contra(k)
            const texto = montoEntero(r[k], d.expresado)
            return (
              // The thread reaches the edge of its part: 320 is what the drawing has to the right of its center.
              <li key={k} data-parte={k} style={{ '--y': `${y}px`, '--hasta': borde === null ? undefined : `${320 - borde}px`, '--largo': texto.length } as CSSProperties}>
                <span className="kpi-valor">{texto}</span>
                <span className="kpi-etiqueta">
                  {nombre}
                  {!perdida && !esCero(r[k]) && `, ${tanto(partes[k])}`}
                  {c && <span className="sub">{c}</span>}
                </span>
                {!simple && borde !== null && <span className="hilo" aria-hidden="true" />}
              </li>
            )
          })}
        </ul>
        <p>
          Vendiste <span className="kpi-valor">{montoEntero(r.ventas, d.expresado)}</span>
          {cambioVentas && ` (${cambioVentas})`}
          {!esCero(r.devoluciones) && (
            <>
              {' '}
              y te devolvieron <span className="kpi-valor">{montoEntero(r.devoluciones, d.expresado)}</span>
            </>
          )}
          .{!simple && (perdida ? ` Este mes no asoma nada ${linea}.` : ` Lo que asoma ${linea} es lo que te queda.`)}
        </p>
      </div>
    </section>
  )
}

/** What is at or under its minimum in this branch. */
function Faltantes() {
  const n = useNegocio()
  // The same list, under the same name, as the Stock screen opens.
  const q = usePaginas(['stock', n.id, n.sucursal.id, '', '', true], (despues) =>
    datos(api.GET('/v1/stock', { params: { ...h(n.id), query: { sucursal_id: n.sucursal.id, bajo_minimo: true, despues } } })),
  )
  if (!q.items.length) return null
  const nombres = q.items.slice(0, 4).map((s) => s.descripcion)
  const uno = q.items.length === 1
  return (
    <li>
      <h3>
        {q.hasNextPage && 'Más de '}
        {q.items.length} {uno ? 'producto' : 'productos'} por reponer
      </h3>
      <p>
        {nombres.join(', ')}
        {q.items.length > 4 && ' y más'}. {uno ? 'Llegó' : 'Llegaron'} al mínimo en la sucursal {n.sucursal.nombre}.
      </p>
      <Link to="/stock?ver=bajo">Ver qué reponer</Link>
    </li>
  )
}

/** The same months for the simple view: one bar each, the one being looked at in ink. */
function Meses({ d }: { d: S['Dashboard'] }) {
  return (
    <section className="meses" aria-labelledby="t-serie">
      <h2 id="t-serie">Ganancia de los últimos meses</h2>
      <Barras
        titulo={`Ganancia por mes, ${unidad(d, { serie: true })}`}
        filas={d.serie.map((s) => ({
          clave: s.mes,
          nombre: mayuscula(nombreMes(s.mes)) + (s.pendiente ? ', sin IPC todavía' : ''),
          valor: Number(s.ganancia),
          texto: montoEntero(s.ganancia, d.expresado),
          destacada: s.mes === d.mes,
          perdida: esNegativo(s.ganancia),
        }))}
        pie={
          <p className="nota">
            {mayuscula(unidad(d, { serie: true }))}
            {d.expresado === 'reales' && d.ipc.base && ', con el IPC del INDEC'}.
          </p>
        }
      />
    </section>
  )
}

const CUANTOS = ['', 'Un mes', 'Dos meses', 'Tres meses', 'Cuatro meses', 'Cinco meses', 'Seis meses']

/** The profit of the last months as the ground the bear walked: a month at a loss is a hole in it. */
function Camino({ d }: { d: S['Dashboard'] }) {
  const valores = d.serie.map((s) => Number(s.ganancia))
  const tope = Math.max(...valores, 0)
  const piso = Math.max(...valores.map((v) => -v), 0)
  const px = 300 / (tope + piso || 1)
  return (
    <section className="camino" aria-labelledby="t-serie">
      <header>
        <h2 id="t-serie">{CUANTOS[d.serie.length] ?? 'Los últimos meses'} de camino</h2>
        <p>
          Ganancia de cada mes, {unidad(d, { serie: true })}
          {d.expresado === 'reales' && d.ipc.base && ', con el IPC del INDEC'}
        </p>
      </header>
      <ol style={{ '--piso': `${piso * px}px`, '--meses': Math.max(d.serie.length, 3) } as CSSProperties}>
        {d.serie.map((s, i) => {
          const v = valores[i]
          const actual = s.mes === d.mes
          const mejor = v === tope && v > 0 && d.serie.length > 1
          const notas = [mejor && 'el mejor', s.pendiente && 'falta el IPC', actual && d.en_curso && `hasta el ${Number(d.hasta.slice(8))}`].filter(Boolean)
          const alto = Math.abs(v) * px
          return (
            <li
              key={s.mes}
              data-actual={actual || undefined}
              data-mejor={mejor || undefined}
              data-perdida={v < 0 || undefined}
              // The label goes on the ground of its month where it fits, and over it where it does not.
              data-adentro={(v > 0 && alto > 112) || undefined}
              style={{ '--alto': `${alto}px`, '--v': Math.abs(v) / Math.max(tope, piso, 1) } as CSSProperties}
            >
              <Huellas />
              <p>
                <strong>{montoEntero(s.ganancia, d.expresado)}</strong>
                <span>{mayuscula(nombreMes(s.mes))}</span>
                {notas.length > 0 && <span className="camino-nota">{notas.join(', ')}</span>}
              </p>
              <span className="terreno" aria-hidden="true" />
            </li>
          )
        })}
      </ol>
    </section>
  )
}

type Orden = 'ventas' | 'ganancia' | 'margen'

function TablaProductos({ d }: { d: S['Dashboard'] }) {
  const [orden, setOrden] = useState<Orden>('ventas')
  const [todos, setTodos] = useState(false)
  const filas = useMemo(() => [...d.por_producto].sort((a, b) => Number(b[orden] ?? 0) - Number(a[orden] ?? 0)), [d.por_producto, orden])
  const visibles = todos ? filas : filas.slice(0, 8)
  const columna = (k: Orden, texto: string, ancha = false) => (
    <th scope="col" className={ancha ? 'num ancha' : 'num'} aria-sort={orden === k ? 'descending' : undefined}>
      <button type="button" onClick={() => setOrden(k)}>
        {texto}
        <span aria-hidden="true">{orden === k ? ' ↓' : ''}</span>
      </button>
    </th>
  )
  return (
    <>
      <div className="desplazable">
        <table className="tabla">
          <thead>
            <tr>
              <th scope="col">Producto</th>
              {columna('ventas', 'Vendido')}
              <th scope="col" className="num ancha">
                Costo
              </th>
              {columna('ganancia', 'Ganancia')}
              {columna('margen', 'Margen', true)}
            </tr>
          </thead>
          <tbody>
            {visibles.map((p) => (
              <tr key={p.id}>
                <th scope="row">
                  {p.nombre}
                  {esNegativo(p.ganancia) && <span className="etiqueta">Se vende a pérdida</span>}
                  {p.margen && <span className="nota sub angosta">Margen {porcentaje(p.margen)}</span>}
                </th>
                <td className="num">{montoEntero(p.ventas, d.expresado)}</td>
                <td className="num ancha">{montoEntero(p.costo, d.expresado)}</td>
                <td className="num">{montoEntero(p.ganancia, d.expresado)}</td>
                <td className="num ancha">{p.margen ? porcentaje(p.margen) : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {filas.length > 8 && (
        <button type="button" className="link" onClick={() => setTodos(!todos)}>
          {todos ? 'Ver menos' : `Ver los ${filas.length} productos`}
        </button>
      )}
    </>
  )
}
