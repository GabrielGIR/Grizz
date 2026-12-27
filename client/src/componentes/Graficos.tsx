import type { CSSProperties, ReactNode } from 'react'

// Ranked bars, in plain HTML: one hue, square, and the one that matters in the colour of the habitat.
// Values are text inks, never the mark's color, and each is printed at its bar's tip.

type Fila = { clave: string; nombre: string; valor: number; texto: string; detalle?: string; destacada?: boolean; perdida?: boolean }

/** `sobre` fixes the scale (100 for a share); else the largest does. */
export function Barras({ filas, sobre, titulo, pie }: { filas: Fila[]; sobre?: number; titulo: string; pie?: ReactNode }) {
  const maximo = sobre ?? Math.max(...filas.map((f) => Math.abs(f.valor)), 0)
  return (
    <figure className="barras" aria-label={titulo}>
      <ul>
        {filas.map((f) => (
          <li key={f.clave} title={f.detalle}>
            <span className="barras-nombre">{f.nombre}</span>
            {/* --v is the share of the track; the track leaves room for the value at the bar's tip. */}
            <span className="barras-pista" style={{ '--v': maximo > 0 ? Math.min(Math.abs(f.valor) / maximo, 1) : 0 } as CSSProperties}>
              <span className="barras-marca" data-destacada={f.destacada || undefined} data-perdida={f.perdida || undefined} />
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
