// The geometry of the month's drawing: an iceberg or a mountain whose visible area is split exactly as the sales were.
// Above the line (y = 0) is the profit; under it, first the expenses and then the cost of what was sold.

export type Punto = [number, number]
export type Reparto = { ganancia: number; gastos: number; costo: number }

type Silueta = { arriba: Punto[]; abajo: Punto[] }

/** Clockwise: `arriba` from the left shore over the summit to the right one, `abajo` back under the line. */
export const POLAR: Silueta = {
  arriba: [[-172, 0], [-150, -52], [-112, -72], [-80, -142], [-50, -182], [54, -187], [82, -124], [118, -100], [142, -40], [176, 0]],
  abajo: [[252, 30], [296, 96], [300, 190], [262, 236], [226, 296], [120, 322], [30, 352], [-70, 330], [-150, 300], [-226, 254], [-286, 168], [-300, 84], [-240, 26]],
}
export const GRIZZLY: Silueta = {
  arriba: [[-216, 0], [-150, -92], [-118, -112], [-66, -206], [-44, -232], [48, -236], [74, -196], [112, -132], [150, -104], [222, 0]],
  abajo: [[262, 60], [290, 120], [302, 200], [318, 300], [-352, 300], [-322, 200], [-296, 130], [-256, 56]],
}

export const area = (p: Punto[]) => Math.abs(p.reduce((s, [x, y], i) => s + x * p[(i + 1) % p.length][1] - p[(i + 1) % p.length][0] * y, 0)) / 2

/** The part of a polygon between two heights. */
export function franja(p: Punto[], desde: number, hasta: number): Punto[] {
  const mitad = (q: Punto[], y: number, dentro: (v: number) => boolean) =>
    q.flatMap((a, i): Punto[] => {
      const b = q[(i + 1) % q.length]
      const corte: Punto[] = dentro(a[1]) === dentro(b[1]) ? [] : [[a[0] + ((y - a[1]) / (b[1] - a[1])) * (b[0] - a[0]), y]]
      return dentro(a[1]) ? [a, ...corte] : corte
    })
  return mitad(mitad(p, desde, (v) => v >= desde), hasta, (v) => v <= hasta)
}

/** Where f, which grows from 0 to 1, reaches the value. */
function buscar(f: (t: number) => number, valor: number) {
  let [a, b] = [0, 1]
  for (let i = 0; i < 40; i++) {
    const m = (a + b) / 2
    if (f(m) < valor) a = m
    else b = m
  }
  return (a + b) / 2
}

/**
 * The silhouette for those shares, which add up to 1. The summit keeps its height and what is under the line grows or
 * shrinks to match it; a profit too small for that lowers the summit instead. At a loss (ganancia 0) nothing shows.
 */
export function masa({ arriba, abajo }: Silueta, { ganancia, gastos, costo }: Reparto) {
  const [izquierda, derecha] = [arriba[0], arriba.at(-1)!]
  const hondo = Math.max(...abajo.map(([, y]) => y))
  // From nothing to a root of full depth that narrows as it goes down, and from there to the full width.
  const bajo = (t: number): Punto[] => {
    const [lleno, alto] = [Math.max(t * 2 - 1, 0), Math.min(t * 2, 1) * 1.05]
    const [orilla, punta] = [0.68 + 0.37 * lleno, 0.42 + 0.63 * lleno]
    return [izquierda, derecha, ...abajo.map(([x, y]): Punto => [x * (orilla + ((punta - orilla) * y) / hondo), y * alto])]
  }
  const hundido = gastos + costo
  const cima = area(arriba)
  const lleno = area(bajo(1))
  const pide = ganancia > 0 ? (cima * hundido) / ganancia : Infinity
  const alto = Math.min(1, (lleno * ganancia) / ((hundido || 1) * cima))
  const bajoLinea = hundido > 0 ? bajo(pide < lleno ? buscar((t) => area(bajo(t)), pide) : 1) : []
  const fondo = Math.max(0, ...bajoLinea.map(([, y]) => y))
  const corte = hundido > 0 ? fondo * buscar((t) => area(franja(bajoLinea, 0, fondo * t)), (area(bajoLinea) * gastos) / hundido) : 0
  return {
    /** How much of its height the summit keeps. */
    alto,
    arriba: arriba.map(([x, y]): Punto => [x, y * alto]),
    gastos: franja(bajoLinea, 0, corte),
    costo: franja(bajoLinea, corte, fondo),
    /** How deep the expenses go, and the whole. */
    corte,
    fondo,
    /** The left side at a depth, or null where there is nothing. */
    borde(y: number) {
      const xs = franja(bajoLinea, y, y + 1).map(([x]) => x)
      return xs.length && y < fondo ? Math.min(...xs) : null
    },
  }
}

/** The month's amounts as shares of the net sales, or of what was spent when it lost money. */
export function reparto(r: { costo: string; gastos: string; ganancia: string }): Reparto {
  const [costo, gastos, ganancia] = [r.costo, r.gastos, r.ganancia].map((x) => Math.max(Number(x), 0))
  const total = costo + gastos + ganancia || 1
  return { costo: costo / total, gastos: gastos / total, ganancia: ganancia / total }
}
