import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useDashboard } from '../api/consultas'
import type { S } from '../api/cliente'
import { Estado } from '../componentes/Estado'
import { Barras, Columnas, Segmentos } from '../componentes/Graficos'
import { esCero, esNegativo, fechaLarga, MEDIOS, mayuscula, mesCorto, montoEntero, nombreMes, porcentaje, sumarMes, variacion } from '../formato'
import type { Expresado, Medio } from '../formato'
import { useNegocio } from '../negocio'

// The owner's month (CU-18): what was sold, what it cost, what was spent, and what is left, product by product.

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

/** Axis ticks, short: $600 mil, $1,2 M, US$400. */
function compacto(n: number, expresado: Expresado) {
  const signo = (n < 0 ? '−' : '') + (expresado === 'oficial' || expresado === 'blue' ? 'US$' : '$')
  const pesos = signo.endsWith('S$') === false
  n = Math.abs(n)
  if (n >= 1_000_000) return signo + (n / 1_000_000).toLocaleString('es-AR', { maximumFractionDigits: 1 }) + ' M'
  if (n >= 1_000 && pesos) return signo + (n / 1_000).toLocaleString('es-AR', { maximumFractionDigits: 0 }) + ' mil'
  return signo + n.toLocaleString('es-AR', { maximumFractionDigits: 0 })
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

  const q = useDashboard(n.id, mes, expresado)

  if (q.isPending) return <Estado tipo="cargando" texto="Calculando el mes…" />
  // A month with no data is not fixed by asking again: back to the current one.
  if (q.isError) return <Estado tipo="error" error={q.error} reintentar={() => (mes ? ir({ mes: '' }) : q.refetch())} />
  const d = q.data
  // While the next month loads, the previous stays dimmed but the control already names the one asked for.
  const visto = mes ?? d.mes
  // A business that sold and spent nothing yet has no numbers to look at: it is told how to get them.
  const r = d.resumen
  if (d.en_curso && d.mes === d.primer_mes && esCero(r.ventas) && esCero(r.gastos) && !n.soloLectura) return <Primeros />
  const primero = d.mes <= d.primer_mes

  return (
    <div className="pagina tablero" data-actualizando={q.isPlaceholderData || undefined}>
      <header className="pagina-cabeza">
        <div>
          <h1>
            {mayuscula(nombreMes(d.mes))} <span className="tenue">{d.mes.slice(0, 4)}</span>
          </h1>
          <p className="nota">{d.en_curso ? `Mes en curso, hasta el ${fechaLarga(d.hasta)}.` : `Del 1 al ${fechaLarga(d.hasta)}.`}</p>
        </div>
      </header>

      <div className="filtros">
        <div className="mes" role="group" aria-label="Mes">
          <button type="button" className="btn-icono" disabled={primero || q.isPlaceholderData} onClick={() => ir({ mes: sumarMes(d.mes, -1) })} aria-label="Mes anterior">
            ←
          </button>
          <span aria-live="polite">{mayuscula(nombreMes(visto, { anio: true }))}</span>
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
      </div>

      <Encabezado d={d} />
      <Cifras d={d} />

      <section className="bloque" aria-labelledby="t-partes">
        <h2 id="t-partes">Qué pasó con lo que vendiste</h2>
        <Partes d={d} />
      </section>

      <section className="bloque" aria-labelledby="t-serie">
        <h2 id="t-serie">Ganancia de los últimos meses</h2>
        <Columnas
          titulo={`Ganancia por mes, ${unidad(d, { serie: true })}`}
          eje={(v) => compacto(v, d.expresado)}
          datos={d.serie.map((s) => ({
            clave: s.mes,
            etiqueta: mesCorto(s.mes),
            valor: Number(s.ganancia),
            texto: montoEntero(s.ganancia, d.expresado),
            nota: s.pendiente ? 'sin el IPC del mes, todavía' : s.mes === d.mes && d.en_curso ? 'mes en curso' : undefined,
            destacada: s.mes === d.mes,
          }))}
        />
      </section>

      <div className="dos">
        <section className="bloque" aria-labelledby="t-categorias">
          <h2 id="t-categorias">Margen por categoría</h2>
          <Barras
            titulo="Margen bruto por categoría"
            sobre={100}
            filas={d.por_categoria.map((c) => ({
              clave: c.id,
              nombre: c.nombre,
              valor: Number(c.margen ?? 0),
              texto: c.margen ? porcentaje(c.margen) : 'Sin ventas',
              detalle: `Vendido ${montoEntero(c.ventas, d.expresado)}, costo ${montoEntero(c.costo, d.expresado)}`,
            }))}
            pie={<p className="nota">Lo que queda de cada venta después de pagar la mercadería, antes de los gastos.</p>}
          />
        </section>
        <section className="bloque" aria-labelledby="t-medios">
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
      </div>

      <section className="bloque" aria-labelledby="t-productos">
        <h2 id="t-productos">Margen por producto</h2>
        <TablaProductos d={d} />
      </section>
    </div>
  )
}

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

function Encabezado({ d }: { d: S['Dashboard'] }) {
  const r = d.resumen
  const delta = !d.en_curso && d.anterior ? cambio(r.ganancia, d.anterior.ganancia) : null
  return (
    <section className="cifra-principal" aria-labelledby="t-ganancia">
      <h2 id="t-ganancia" className="cifra-etiqueta">
        Ganancia de {nombreMes(d.mes)}
        {d.expresado !== 'pesos' && <span className="tenue">, {unidad(d)}</span>}
      </h2>
      <p className="cifra" data-negativa={esNegativo(r.ganancia) || undefined}>
        {montoEntero(r.ganancia, d.expresado)}
      </p>
      <p className="cifra-detalle">
        {r.margen ? `Es el ${porcentaje(r.margen)} de lo que vendiste.` : 'Todavía no hay ventas este mes.'}
        {delta && ` ${variacion(delta)} frente a ${nombreMes(sumarMes(d.mes, -1))}.`}
        {d.en_curso && ' Lo comparás con el mes anterior cuando cierre.'}
      </p>
      {d.expresado === 'reales' && d.ipc.pendiente && (
        <p className="nota">
          El INDEC todavía no publicó la inflación de {nombreMes(d.mes)}: este mes queda en pesos de {nombreMes(d.mes)}
          {d.ipc.base && `, y los anteriores, en pesos de ${nombreMes(d.ipc.base)}`}.
        </p>
      )}
      {d.sin_cotizacion && <p className="nota">Falta la cotización de algunos días: lo de esos días no está sumado.</p>}
      {d.expresado === 'reales' && !d.ipc.pendiente && d.ipc.base && (
        <p className="nota">Los meses anteriores están pasados a pesos de {nombreMes(d.ipc.base)} con el IPC del INDEC.</p>
      )}
    </section>
  )
}

function Cifras({ d }: { d: S['Dashboard'] }) {
  const r = d.resumen
  const a = !d.en_curso ? d.anterior : null
  const cifras: [string, 'ventas' | 'devoluciones' | 'costo' | 'gastos'][] = [
    ['Ventas', 'ventas'],
    ['Devoluciones', 'devoluciones'],
    ['Costo de lo vendido', 'costo'],
    ['Gastos', 'gastos'],
  ]
  return (
    <ul className="kpis">
      {cifras.map(([nombre, k]) => {
        const c = a ? cambio(r[k], a[k]) : null
        return (
          <li key={k}>
            <span className="kpi-etiqueta">{nombre}</span>
            <span className="kpi-valor">{montoEntero(r[k], d.expresado)}</span>
            {c && <span className="kpi-cambio">{variacion(c)} frente a {mesCorto(sumarMes(d.mes, -1))}</span>}
          </li>
        )
      })}
    </ul>
  )
}

/** RN-19 as one whole: sales net of refunds = cost of what was sold + expenses + profit. */
function Partes({ d }: { d: S['Dashboard'] }) {
  const r = d.resumen
  if (esNegativo(r.ganancia))
    return (
      <p className="nota">
        Este mes los costos y los gastos superaron a las ventas: perdiste {montoEntero(r.ganancia.slice(1), d.expresado)}.
      </p>
    )
  return (
    <Segmentos
      titulo="De lo que vendiste, cuánto fue costo, gastos y ganancia"
      partes={[
        { nombre: 'Costo de lo vendido', valor: Number(r.costo), texto: montoEntero(r.costo, d.expresado), tono: 'claro' },
        { nombre: 'Gastos', valor: Number(r.gastos), texto: montoEntero(r.gastos, d.expresado), tono: 'medio' },
        { nombre: 'Ganancia', valor: Number(r.ganancia), texto: montoEntero(r.ganancia, d.expresado), tono: 'tinta' },
      ]}
    />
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
