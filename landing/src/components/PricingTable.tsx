import { useState } from 'react'
import { fmt } from '../format'
import { Figure } from './Figure'
import { Reveal } from './Reveal'

// The prices: the three plans compared in one large, quiet table.
// Answers are words, never ticks; Pro, the recommended plan, is marked only by its own tone from top to bottom.
// The last column is custom work, apart from Grizz: one text across the rows, since none of them applies to it.

type Plan = { nombre: string; mes: number; anio: number; para: string; pronto?: boolean; destacado?: boolean }

const PLANES: Plan[] = [
  { nombre: 'Básico', mes: 6, anio: 60, para: 'Para uno o dos, con un punto de venta.' },
  { nombre: 'Pro', mes: 15, anio: 150, para: 'Para el negocio con empleados que necesita seguir la inflación.', destacado: true },
  { nombre: 'Avanzado', mes: 29, anio: 290, para: 'Para varios locales o venta online.', pronto: true },
]

const MEDIDA = {
  nombre: 'A medida',
  precio: 'A convenir',
  periodo: 'según el proyecto',
  para: 'Si te gusta Grizz pero tu negocio necesita algo propio.',
  texto:
    'Un sistema hecho para tu negocio, con tus procesos, tus reportes y tus integraciones. Es un desarrollo aparte de Grizz: lo hablamos y te pasamos un presupuesto.',
  accion: 'Pedí un presupuesto',
}

const NO = 'No incluido'
const SI = 'Incluido'

const FILAS: [string, string, string, string][] = [
  ['Sucursales', '1', '1, y extras a US$4 por mes', '2, y extras a US$4 por mes'],
  ['Usuarios, además del dueño', '2', '5', 'Sin límite'],
  ['Stock, compras, ventas y gastos', SI, SI, SI],
  ['Ganancia del mes y margen por producto', SI, SI, SI],
  ['Ganancia ajustada por inflación y dólar', NO, SI, SI],
  ['Aumentos de precios con vista previa', NO, SI, SI],
  ['Alertas de stock y exportación a Excel', NO, SI, SI],
  ['Flujo de caja proyectado', NO, NO, SI],
  ['Mercado Pago y Tiendanube', NO, NO, SI],
  ['Comparación entre períodos', NO, NO, SI],
  ['Tus datos en CSV', 'Siempre', 'Siempre', 'Siempre'],
]

const usd = (n: number) => 'US$' + fmt(n, 0)
// The yearly price per month: US$12,50, never rounded to a price that does not exist.
const porMes = (n: number) => 'US$' + fmt(n, Number.isInteger(n) ? 0 : 2)

export function PricingTable() {
  const [anual, setAnual] = useState(false)

  const periodo = (
    <div role="group" aria-label="Forma de pago" className="seg">
      <button type="button" aria-pressed={!anual} onClick={() => setAnual(false)}>
        Por mes
      </button>
      <button type="button" aria-pressed={anual} onClick={() => setAnual(true)}>
        Por año, 2 meses gratis
      </button>
    </div>
  )

  const precio = (p: Plan) => (
    <>
      <Figure value={anual ? p.anio : p.mes} format={usd} className="pt-price" />
      <span className="pt-period">
        {anual ? `por año, equivale a ${porMes(p.anio / 12)} por mes` : 'por mes'}
        {p.pronto ? ' · próximamente' : ''}
      </span>
    </>
  )

  const medida = (
    <>
      <span className="pt-price">{MEDIDA.precio}</span>
      <span className="pt-period">{MEDIDA.periodo}</span>
    </>
  )
  const pedir = (
    <button type="button" className="btn btn-quiet">
      {MEDIDA.accion}
    </button>
  )

  const accion = (p: Plan) =>
    p.pronto ? (
      <span className="pt-soon">Todavía no se puede contratar</span>
    ) : (
      <button type="button" className={p.destacado ? 'btn' : 'btn btn-quiet'}>
        Probá 30 días gratis
      </button>
    )

  return (
    <section id="precios" className="section pt" aria-labelledby="precios-t">
      <Reveal>
        <table className="pt-table">
          <caption className="sr-only">Comparación de los planes de Grizz</caption>
          <colgroup>
            <col className="pt-col-label" />
            {PLANES.map((p) => (
              <col key={p.nombre} className={p.destacado ? 'is-featured' : undefined} />
            ))}
            <col />
          </colgroup>
          <thead>
            <tr>
              <td className="pt-corner">
                <h2 id="precios-t">Precios</h2>
                {periodo}
              </td>
              {PLANES.map((p) => (
                <th key={p.nombre} scope="col" className={p.destacado ? 'is-featured' : p.pronto ? 'is-soon' : undefined}>
                  <span className="pt-name">
                    {p.nombre}
                    {p.destacado ? <span className="sr-only">, recomendado</span> : null}
                  </span>
                  {precio(p)}
                  <span className="pt-for">{p.para}</span>
                </th>
              ))}
              <th scope="col" className="is-custom">
                <span className="pt-name">{MEDIDA.nombre}</span>
                {medida}
                <span className="pt-for">{MEDIDA.para}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {FILAS.map(([que, ...valores], fila) => (
              <tr key={que}>
                <th scope="row">{que}</th>
                {valores.map((v, i) => (
                  <td key={i} className={(PLANES[i].destacado ? 'is-featured' : '') + (v === NO ? ' is-no' : '')}>
                    {v}
                  </td>
                ))}
                {fila === 0 ? (
                  <td rowSpan={FILAS.length} className="is-custom pt-custom">
                    {MEDIDA.texto}
                  </td>
                ) : null}
              </tr>
            ))}
            <tr className="pt-actions">
              <td />
              {PLANES.map((p) => (
                <td key={p.nombre} className={p.destacado ? 'is-featured' : undefined}>
                  {accion(p)}
                </td>
              ))}
              <td className="is-custom">{pedir}</td>
            </tr>
          </tbody>
        </table>
      </Reveal>

      {/* Phone: one block per plan, the same rows as pairs. Hidden from desktop and from assistive tech there. */}
      <div className="pt-blocks">
        <div className="pt-blocks-head">
          {/* The desktop h2 names the section even while hidden; this one is the heading readers meet on a phone. */}
          <h2 className="pt-blocks-title">Precios</h2>
          {periodo}
        </div>
        {PLANES.map((p, i) => (
          <div key={p.nombre} className={'pt-block' + (p.destacado ? ' is-featured' : '') + (p.pronto ? ' is-soon' : '')}>
            <h3 className="pt-name">
              {p.nombre}
              {p.destacado ? <span className="sr-only">, recomendado</span> : null}
            </h3>
            {precio(p)}
            <p className="pt-for">{p.para}</p>
            <dl>
              {FILAS.map(([que, ...valores]) => (
                <div key={que} className={valores[i] === NO ? 'is-no' : undefined}>
                  <dt>{que}</dt>
                  <dd>{valores[i]}</dd>
                </div>
              ))}
            </dl>
            {accion(p)}
          </div>
        ))}
        <div className="pt-block">
          <h3 className="pt-name">{MEDIDA.nombre}</h3>
          {medida}
          <p className="pt-for">{MEDIDA.para}</p>
          <p className="pt-custom">{MEDIDA.texto}</p>
          {pedir}
        </div>
      </div>

      <p className="pt-note">
        Precios finales en dólares, sin IVA aparte. Se pagan en pesos al dólar oficial del día, por transferencia o con un link de
        Mercado Pago. Todos los planes empiezan con 30 días gratis, con todo lo de Pro y sin tarjeta.
      </p>
    </section>
  )
}
