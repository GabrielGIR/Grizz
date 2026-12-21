import { useEffect, useRef, useState } from 'react'
import type { CSSProperties, ReactNode, RefObject } from 'react'
import { ars, fmt, pct } from '../format'

// Pieces of the app with sample data. The figures add up: see .taste-skill/check-ejemplos.mjs.

const p = {
  ink: 'var(--ink)',
  muted: 'var(--muted)',
  sheet: 'var(--sheet)',
  line: 'var(--line)',
  surface: 'var(--surface)',
  ground: 'var(--ground)',
}
const NUM: CSSProperties = { fontVariantNumeric: 'tabular-nums' }
const rule = '1px solid ' + p.line

function useCompact(limit: number) {
  const ref = useRef<HTMLDivElement>(null)
  const [compact, setCompact] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => setCompact(el.clientWidth < limit)
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    return () => observer.disconnect()
  }, [limit])
  return [ref, compact] as const
}

function Panel({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div data-ui="" style={{ background: p.surface, color: p.ink, fontSize: 15, lineHeight: 1.4, padding: 20, display: 'flex', flexDirection: 'column', gap: 16 }}>
      <p style={{ margin: 0, fontWeight: 500 }}>{title}</p>
      {children}
    </div>
  )
}

function Sheet({ children, compactRef, pad = 20, size = 15 }: { children: ReactNode; compactRef?: RefObject<HTMLDivElement | null>; pad?: number; size?: number }) {
  return (
    <div ref={compactRef} data-ui="" style={{ background: p.sheet, color: p.ink, border: rule, fontSize: size, lineHeight: 1.4, padding: pad, display: 'flex', flexDirection: 'column', gap: 16 }}>
      {children}
    </div>
  )
}

function Field({ label, value, focus, wide }: { label: string; value: string; focus?: boolean; wide?: boolean }) {
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 6, minWidth: 0, gridColumn: wide ? '1 / -1' : undefined }}>
      <span style={{ fontSize: 13, color: p.muted }}>{label}</span>
      <span style={{ ...NUM, background: p.ground, padding: '10px 12px', outline: focus ? '2px solid ' + p.ink : 'none', outlineOffset: -2, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
        {value}
        {focus ? <span aria-hidden="true" className="caret" /> : null}
      </span>
    </div>
  )
}

function Footer({ total, action }: { total?: string; action: string }) {
  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: total ? 'space-between' : 'flex-end', gap: 12 }}>
      {total ? (
        <span style={NUM}>
          {'Total '}
          <strong style={{ fontWeight: 500 }}>{total}</strong>
        </span>
      ) : null}
      <span style={{ background: p.ink, color: p.ground, fontWeight: 500, fontSize: 14, padding: '10px 14px' }}>{action}</span>
    </div>
  )
}

const grid: CSSProperties = { display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: 12 }

/** A purchase being entered. */
export function CompraForm() {
  return (
    <Panel title="Nueva compra">
      <div style={grid}>
        <Field label="Proveedor" value="Distribuidora Norte" />
        <Field label="Fecha" value="3/11/2026" />
        <Field label="Producto" value="Casco integral · Talle M · Negro" wide />
        <Field label="Cantidad" value="10" />
        <Field label="Costo unitario" value="$52.000" focus />
      </div>
      <Footer total="$520.000" action="Registrar compra" />
    </Panel>
  )
}

function Change({ label, from, to, first }: { label: string; from: string; to: string; first?: boolean }) {
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', gap: 16, padding: '10px 0', borderTop: first ? 'none' : rule }}>
      <span style={{ color: p.muted }}>{label}</span>
      <span style={NUM}>
        <span style={{ color: p.muted }}>{from}</span>
        {' → '}
        <strong style={{ fontWeight: 500 }}>{to}</strong>
      </span>
    </div>
  )
}

/** What the purchase changed: stock, average cost and margin. */
export function StockResult() {
  return (
    <Sheet>
      <div>
        <p style={{ margin: 0, fontWeight: 500 }}>Casco integral · Talle M · Negro</p>
        <p style={{ margin: 0, fontSize: 13, color: p.muted }}>Precio de lista $92.000</p>
      </div>
      <div>
        <Change label="Stock" from="5 u." to="15 u." first />
        <Change label="Costo promedio" from="$48.400" to="$50.800" />
        <Change label="Margen" from="47,4 %" to="44,8 %" />
      </div>
      <p style={{ margin: 0, fontSize: 13, color: p.muted }}>Subió el costo: al mismo precio, cada casco deja 2,6 puntos menos.</p>
    </Sheet>
  )
}

const VENTA: [string, number, number][] = [
  ['Casco integral · Talle M · Negro', 1, 92000],
  ['Aceite 4T 1 L', 2, 9800],
]

/** A sale paid with two methods. */
export function VentaForm() {
  return (
    <Panel title="Nueva venta">
      <div>
        {VENTA.map(([name, q, price], i) => (
          <div key={name} style={{ display: 'flex', justifyContent: 'space-between', gap: 16, padding: '10px 0', borderTop: i ? rule : 'none' }}>
            <span style={{ minWidth: 0 }}>
              {name}
              <span style={{ display: 'block', fontSize: 13, color: p.muted, ...NUM }}>{q + ' × ' + ars(price)}</span>
            </span>
            <span style={NUM}>{ars(q * price)}</span>
          </div>
        ))}
      </div>
      <div style={grid}>
        <Field label="Efectivo" value="$60.000" />
        <Field label="Mercado Pago" value="$51.600" focus />
      </div>
      <Footer total="$111.600" action="Cobrar" />
    </Panel>
  )
}

/** The receipt of that sale, 80 mm ticket. */
export function Ticket() {
  const line: CSSProperties = { display: 'flex', justifyContent: 'space-between', gap: 12 }
  const block: CSSProperties = { borderTop: rule, paddingTop: 10, display: 'flex', flexDirection: 'column', gap: 4 }
  return (
    <Sheet pad={18} size={13}>
      <div style={{ textAlign: 'center', ...NUM }}>
        <p style={{ margin: 0, fontWeight: 500, fontSize: 14 }}>Comprobante 0001-00000318</p>
        <p style={{ margin: 0, color: p.muted }}>14/11/2026 · 17:42</p>
      </div>
      <div style={{ ...block, ...NUM }}>
        {VENTA.map(([name, q, price]) => (
          <div key={name} style={line}>
            <span>{q + ' × ' + name}</span>
            <span>{ars(q * price)}</span>
          </div>
        ))}
      </div>
      <div style={{ ...block, ...NUM }}>
        <div style={{ ...line, fontWeight: 500, fontSize: 14 }}>
          <span>Total</span>
          <span>$111.600</span>
        </div>
        <div style={{ ...line, color: p.muted }}>
          <span>Efectivo</span>
          <span>$60.000</span>
        </div>
        <div style={{ ...line, color: p.muted }}>
          <span>Mercado Pago</span>
          <span>$51.600</span>
        </div>
      </div>
      <p style={{ ...block, margin: 0, textAlign: 'center', fontWeight: 500, display: 'block' }}>Documento no válido como factura</p>
    </Sheet>
  )
}

/** An expense being entered. */
export function GastoForm() {
  return (
    <Panel title="Nuevo gasto">
      <div style={grid}>
        <Field label="Fecha" value="1/11/2026" />
        <Field label="Categoría" value="Alquiler" />
        <Field label="Monto" value="$420.000" focus />
        <Field label="Descripción" value="Alquiler del local" />
      </div>
      <Footer action="Registrar gasto" />
    </Panel>
  )
}

const PRODUCTOS: [string, number, number][] = [
  ['Casco integral · Talle M', 1288000, 711200],
  ['Cubierta 90/90-18', 902000, 583000],
  ['Aceite 4T 1 L', 1176000, 912000],
  ['Kit de arrastre CB190', 1062000, 940500],
  ['Otros 38 productos', 392000, 268500],
]
const VENTAS = PRODUCTOS.reduce((s, r) => s + r[1], 0)
const COSTO = PRODUCTOS.reduce((s, r) => s + r[2], 0)
const GASTOS = 792400
export const GANANCIA = VENTAS - COSTO - GASTOS

/** The month's close: profit and margin per product. */
export function CierreMes() {
  const [ref, compact] = useCompact(560)
  const kpis: [string, string, string?][] = [
    ['Ventas', ars(VENTAS)],
    ['Costo de lo vendido', ars(COSTO)],
    ['Gastos', ars(GASTOS)],
    ['Ganancia', ars(GANANCIA), pct((GANANCIA / VENTAS) * 100) + ' de las ventas'],
  ]
  const cell: CSSProperties = { textAlign: 'right', padding: '10px 8px', whiteSpace: 'nowrap' }
  const heads = compact ? ['Producto', 'Ventas', 'Margen'] : ['Producto', 'Ventas', 'Costo', 'Margen']
  return (
    <Sheet compactRef={ref} pad={compact ? 16 : 24}>
      <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'baseline', gap: 8 }}>
        <p style={{ margin: 0, fontWeight: 500, fontSize: 17 }}>Noviembre 2026</p>
        <p style={{ margin: 0, fontSize: 13, color: p.muted, ...NUM }}>Real +4,9 % · IPC INDEC 3,0 %</p>
      </div>
      <dl style={{ margin: 0, display: 'grid', gridTemplateColumns: compact ? '1fr 1fr' : 'repeat(4, minmax(0, 1fr))', border: rule }}>
        {kpis.map(([k, v, note], i) => (
          <div key={k} style={{ padding: '12px 14px', display: 'flex', flexDirection: 'column', gap: 4, borderLeft: (compact ? i % 2 : i) ? rule : 'none', borderTop: compact && i > 1 ? rule : 'none' }}>
            <dt style={{ fontSize: 13, color: p.muted }}>{k}</dt>
            <dd style={{ margin: 0, fontSize: 17, fontWeight: 500, ...NUM }}>{v}</dd>
            {note ? <dd style={{ margin: 0, fontSize: 13, color: p.muted, ...NUM }}>{note}</dd> : null}
          </div>
        ))}
      </dl>
      <div>
        <p style={{ margin: '0 0 6px', fontWeight: 500 }}>Margen por producto</p>
        <table style={{ width: '100%', borderCollapse: 'collapse', ...NUM }}>
          <thead>
            <tr>
              {heads.map((h, i) => (
                <th key={h} scope="col" style={{ textAlign: i ? 'right' : 'left', fontSize: 13, fontWeight: 400, color: p.muted, padding: '6px 8px' }}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {PRODUCTOS.map(([name, v, c], i) => (
              <tr key={name} style={{ borderTop: rule, background: i === 0 ? p.ground : 'transparent' }}>
                <th scope="row" style={{ textAlign: 'left', fontWeight: 400, padding: '10px 8px' }}>{name}</th>
                <td style={cell}>{ars(v)}</td>
                {compact ? null : <td style={cell}>{ars(c)}</td>}
                <td style={{ ...cell, fontWeight: 500 }}>{pct(((v - c) / v) * 100)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p style={{ margin: 0, fontSize: 13, color: p.muted }}>Datos de ejemplo.</p>
    </Sheet>
  )
}

/** The title row of a sheet: what it shows, and its scope on the right. */
function Head({ title, note }: { title: string; note: string }) {
  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'baseline', gap: 8 }}>
      <p style={{ margin: 0, fontWeight: 500 }}>{title}</p>
      <p style={{ margin: 0, fontSize: 13, color: p.muted, ...NUM }}>{note}</p>
    </div>
  )
}

const AUMENTO = 10
const CASCOS: [string, number][] = [
  ['Casco integral · Talle M', 92000],
  ['Casco rebatible · Talle L', 118000],
  ['Casco jet · Talle S', 64000],
]
const EN_CASCOS = 9

/** A price increase over a category, previewed before it is applied (RN-23). */
export function AumentoPrecios() {
  return (
    <Sheet>
      <Head title="Aumento de precios" note={EN_CASCOS + ' productos'} />
      <div style={grid}>
        <Field label="Categoría" value="Cascos" />
        <Field label="Aumento" value={AUMENTO + ' %'} focus />
      </div>
      <div>
        {CASCOS.map(([name, price], i) => (
          <Change key={name} label={name} from={ars(price)} to={ars(Math.round(price * (1 + AUMENTO / 100)))} first={i === 0} />
        ))}
        <p style={{ margin: 0, padding: '10px 0', borderTop: rule, color: p.muted }}>{`Y ${EN_CASCOS - CASCOS.length} productos más`}</p>
      </div>
      <Footer action={`Aplicar a ${EN_CASCOS} productos`} />
    </Sheet>
  )
}

// Stock at the end of November against each product's minimum. The helmet: 15 after the purchase, 14 sold.
const BAJO_MINIMO: [string, number, number][] = [
  ['Casco integral · Talle M', 1, 3],
  ['Cubierta 90/90-18', 2, 6],
  ['Aceite 4T 1 L', 9, 24],
]

/** The products under their minimum stock (RN-24). */
export function StockBajo() {
  return (
    <Sheet>
      <Head title="Stock bajo el mínimo" note={BAJO_MINIMO.length + ' productos'} />
      <div>
        {BAJO_MINIMO.map(([name, stock, min], i) => (
          <div key={name} style={{ display: 'flex', justifyContent: 'space-between', gap: 16, padding: '10px 0', borderTop: i ? rule : 'none' }}>
            <span style={{ minWidth: 0 }}>
              {name}
              <span style={{ display: 'block', fontSize: 13, color: p.muted, ...NUM }}>{'Mínimo ' + min + ' u.'}</span>
            </span>
            <strong style={{ ...NUM, fontWeight: 500, whiteSpace: 'nowrap' }}>{stock + ' u.'}</strong>
          </div>
        ))}
      </div>
      <p style={{ margin: 0, fontSize: 13, color: p.muted }}>Al 30/11/2026</p>
    </Sheet>
  )
}

// Each sale converts at its own day's rate (RN-22); these are what November's sample rates average to.
const OFICIAL = 1650
const BLUE = 1700

/** The month in pesos and in dollars. */
export function EnDolares() {
  const usd = (n: number) => 'US$' + fmt(Math.round(n))
  const cell: CSSProperties = { textAlign: 'right', padding: '10px 0 10px 10px', whiteSpace: 'nowrap' }
  const filas: [string, number][] = [
    ['Ventas', VENTAS],
    ['Ganancia', GANANCIA],
  ]
  return (
    <Sheet>
      <Head title="Noviembre 2026" note="En pesos y en dólares" />
      <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 14, ...NUM }}>
        <thead>
          <tr>
            <td />
            {['Pesos', 'Oficial', 'Blue'].map((h) => (
              <th key={h} scope="col" style={{ textAlign: 'right', fontSize: 13, fontWeight: 400, color: p.muted, padding: '6px 0 6px 10px' }}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {filas.map(([k, v]) => (
            <tr key={k} style={{ borderTop: rule }}>
              <th scope="row" style={{ textAlign: 'left', fontWeight: 400, padding: '10px 0' }}>
                {k}
              </th>
              <td style={cell}>{ars(v)}</td>
              <td style={cell}>{usd(v / OFICIAL)}</td>
              <td style={cell}>{usd(v / BLUE)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p style={{ margin: 0, fontSize: 13, color: p.muted, ...NUM }}>{`Cada venta, al dólar de su día. En promedio, oficial ${ars(OFICIAL)} y blue ${ars(BLUE)}.`}</p>
    </Sheet>
  )
}
