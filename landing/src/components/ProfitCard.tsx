import { useState } from 'react'
import { ars, fmt, signedPct } from '../format'

const realGrowth = (nominal: number, inflation: number) => ((1 + nominal / 100) / (1 + inflation / 100) - 1) * 100

// Sample month. The figures add up: see .taste-skill/check-ejemplos.mjs.
const MONTH = 'noviembre'
const NOMINAL = 8
const INFLATION = 3
const SALES = 4820000
const PROFIT = 612400

type Mode = 'nominal' | 'real'

/** Sample month summary: sales growth shown nominal or inflation-adjusted. */
export function ProfitCard() {
  const [mode, setMode] = useState<Mode>('nominal')
  const value = mode === 'nominal' ? NOMINAL : realGrowth(NOMINAL, INFLATION)
  const stats: [string, string][] = [
    ['Ventas', ars(SALES)],
    ['Ganancia', ars(PROFIT)],
    ['Margen', fmt((PROFIT / SALES) * 100, 1) + ' %'],
  ]
  return (
    <div data-ui="" className="profit">
      <div className="profit-top">
        <p className="profit-title">{'Ventas de ' + MONTH + ' frente al mes anterior'}</p>
        <div role="group" aria-label="Cómo ver la variación" className="seg">
          {(['nominal', 'real'] as const).map((key) => (
            <button key={key} type="button" aria-pressed={mode === key} onClick={() => setMode(key)}>
              {key === 'nominal' ? 'Nominal' : 'Real'}
            </button>
          ))}
        </div>
      </div>
      <div>
        <p className="profit-value" aria-live="polite">
          {signedPct(value)}
        </p>
        <p className="profit-note">
          {mode === 'nominal'
            ? 'En pesos de cada mes, sin descontar la inflación.'
            : 'Descontada la inflación del mes, ' + fmt(INFLATION, 1) + ' %.'}
        </p>
      </div>
      <dl className="profit-stats">
        {stats.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
      <p className="profit-note">Datos de ejemplo.</p>
    </div>
  )
}
