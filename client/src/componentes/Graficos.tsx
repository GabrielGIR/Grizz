import { useId, useState } from 'react'
import type { CSSProperties, ReactNode } from 'react'

// The dashboard's charts, in plain HTML. Grizz is gray: the mark that matters is ink, the rest a lighter step.
// Bars are thin with a 4px rounded data end, square at the baseline; values are text inks, never the mark's color;
// every value is also in a label, the axis or the table, and hover or focus shows it in a tooltip.

/** A round axis through zero: 4 to 6 steps of 1, 2, 2.5 or 5 × 10ⁿ. Months at a loss go below the line. */
function escala(valores: number[]) {
  const [maximo, minimo] = [Math.max(...valores, 0), Math.min(...valores, 0)]
  if (maximo === minimo) return { tope: 1, piso: 0, marcas: [0] }
  const crudo = (maximo - minimo) / 4
  const p = 10 ** Math.floor(Math.log10(crudo))
  const paso = [1, 2, 2.5, 5, 10].map((m) => m * p).find((x) => x >= crudo)!
  const [arriba, abajo] = [Math.ceil(maximo / paso), Math.ceil(-minimo / paso)]
  return { tope: arriba * paso, piso: -abajo * paso, marcas: Array.from({ length: arriba + abajo + 1 }, (_, i) => (i - abajo) * paso) }
}

type Columna = { clave: string; etiqueta: string; valor: number; texto: string; nota?: string; destacada?: boolean }

/** Columns over time: the chosen month in ink and labeled on its cap, the others gray; the tooltip carries every value. */
export function Columnas({ datos, eje, titulo }: { datos: Columna[]; eje: (n: number) => string; titulo: string }) {
  const [activa, setActiva] = useState<number | null>(null)
  const { tope, piso, marcas } = escala(datos.map((d) => d.valor))
  const alto = (v: number) => `${((v - piso) / (tope - piso)) * 100}%`
  const cero = alto(0)
  const id = useId()
  return (
    <figure className="columnas" aria-labelledby={id}>
      <figcaption id={id} className="sr-only">
        {titulo}
      </figcaption>
      <div className="columnas-plano">
        <div className="eje" aria-hidden="true">
          {marcas.map((m) => (
            <span key={m} data-cero={m === 0 || undefined} style={{ bottom: alto(m) }}>
              <i>{eje(m)}</i>
            </span>
          ))}
        </div>
        <ol className="columnas-barras">
          {datos.map((d, i) => (
            <li key={d.clave}>
              <button
                type="button"
                className="columna"
                data-destacada={d.destacada || undefined}
                aria-label={`${d.etiqueta}: ${d.texto}${d.nota ? ', ' + d.nota : ''}`}
                onPointerEnter={() => setActiva(i)}
                onPointerLeave={() => setActiva(null)}
                onFocus={() => setActiva(i)}
                onBlur={() => setActiva(null)}
              >
                {d.destacada && (
                  <span className="columna-valor" style={{ bottom: alto(Math.max(d.valor, 0)) }}>
                    {d.texto}
                  </span>
                )}
                <span
                  className="columna-marca"
                  data-perdida={d.valor < 0 || undefined}
                  style={d.valor < 0 ? { bottom: alto(d.valor), height: `calc(${cero} - ${alto(d.valor)})` } : { bottom: cero, height: `calc(${alto(d.valor)} - ${cero})` }}
                />
              </button>
              <span className="columna-etiqueta" aria-hidden="true">
                {d.etiqueta}
              </span>
              {activa === i && (
                <span className="tooltip" role="presentation">
                  <strong>{d.texto}</strong>
                  <span>{d.etiqueta}</span>
                  {d.nota && <span>{d.nota}</span>}
                </span>
              )}
            </li>
          ))}
        </ol>
      </div>
    </figure>
  )
}

type Parte = { nombre: string; valor: number; texto: string; tono: 'tinta' | 'medio' | 'claro' }

/** One whole split into parts: the tall segmented bar, its share printed in each block that fits it, a legend below. */
export function Segmentos({ partes, titulo }: { partes: Parte[]; titulo: string }) {
  const total = partes.reduce((s, p) => s + Math.max(p.valor, 0), 0)
  const [activa, setActiva] = useState<number | null>(null)
  if (total <= 0) return null
  const tanto = (v: number) => (Math.round((v / total) * 1000) / 10).toFixed(1).replace('.', ',') + ' %'
  return (
    <figure className="segmentos" aria-label={titulo}>
      <div className="segmentos-barra">
        {partes.map((p, i) => {
          const ancho = (Math.max(p.valor, 0) / total) * 100
          if (ancho === 0) return null
          return (
            <button
              key={p.nombre}
              type="button"
              className="segmento"
              data-tono={p.tono}
              style={{ flexGrow: ancho }}
              aria-label={`${p.nombre}: ${p.texto}, ${tanto(p.valor)}`}
              onPointerEnter={() => setActiva(i)}
              onPointerLeave={() => setActiva(null)}
              onFocus={() => setActiva(i)}
              onBlur={() => setActiva(null)}
            >
              {/* A block too narrow for its share prints none: hover, focus and the legend still give it. */}
              {ancho >= 9 && <span aria-hidden="true">{tanto(p.valor)}</span>}
              {activa === i && (
                <span className="tooltip" role="presentation">
                  <strong>{p.texto}</strong>
                  <span>
                    {p.nombre}, {tanto(p.valor)}
                  </span>
                </span>
              )}
            </button>
          )
        })}
      </div>
      <ul className="leyenda">
        {partes.map((p) => (
          <li key={p.nombre}>
            <span className="muestra" data-tono={p.tono} aria-hidden="true" />
            {p.nombre} <span className="leyenda-valor">{p.texto}</span>
          </li>
        ))}
      </ul>
    </figure>
  )
}

type Fila = { clave: string; nombre: string; valor: number; texto: string; detalle?: string }

/** Ranked horizontal bars, one hue, each value at its tip. `sobre` fixes the scale (100 for a share); else the largest. */
export function Barras({ filas, sobre, titulo, pie }: { filas: Fila[]; sobre?: number; titulo: string; pie?: ReactNode }) {
  const maximo = sobre ?? Math.max(...filas.map((f) => f.valor), 0)
  return (
    <figure className="barras" aria-label={titulo}>
      <ul>
        {filas.map((f) => (
          <li key={f.clave} title={f.detalle}>
            <span className="barras-nombre">{f.nombre}</span>
            {/* --v is the share of the track; the track leaves room for the value at the bar's tip. */}
            <span className="barras-pista" style={{ '--v': maximo > 0 ? Math.min(Math.max(f.valor, 0) / maximo, 1) : 0 } as CSSProperties}>
              <span className="barras-marca" />
              <span className="barras-valor">{f.texto}</span>
            </span>
            {f.detalle && <span className="sr-only">{f.detalle}</span>}
          </li>
        ))}
      </ul>
      {pie}
    </figure>
  )
}
