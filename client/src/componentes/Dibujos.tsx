import { useId } from 'react'
import { useTema, useVista } from '../tema'
import { GRIZZLY, POLAR } from './habitat'
import type { masa, Punto } from './habitat'

// Our own drawings of the bears and where they live: the iceberg and its sea in light, the mountain and its forest in dark.

const PATAS = [
  'M-52 -40C-55 -30 -53 -18 -50 -10C-49 -6 -50 -2 -50 0L-32 0C-31 -1.5 -33 -3.5 -36 -4C-36 -14 -33 -26 -32 -40Z',
  'M-42 -40C-45 -30 -43 -18 -40 -10C-39 -6 -40 -2 -40 0L-22 0C-21 -1.5 -23 -3.5 -26 -4C-26 -14 -23 -26 -22 -40Z',
  'M3 -38C3 -26 4 -14 5 -4C5 -2 4 -1 4 0L20 0C21 -1.5 19 -3.5 16 -4.5C16 -14 18 -26 19 -38Z',
  'M13 -38C13 -26 14 -14 15 -4C15 -2 14 -1 14 0L30 0C31 -1.5 29 -3.5 26 -4.5C26 -14 28 -26 29 -38Z',
]
const CUERPO = {
  oscuro: 'M-42 -25C-51 -27 -57 -33 -57 -41C-57 -51 -49 -58 -37 -59C-27 -60 -18 -57 -8 -58C2 -60 9 -65 16 -65C23 -65 28 -61 32 -57C35 -55 37 -54 39 -54C39 -57 41 -59 43.5 -58.5C46 -58 46.5 -55 45 -53C48 -51.5 51 -48 53 -44.5C55 -42 57 -41 59 -40C61.5 -39.3 61.5 -36 59 -35.5C56 -35 53 -34.5 50.5 -33.5C47 -32 43 -32 40 -32.5C36 -32.5 32 -31 29 -28C27 -26.5 26 -25 25 -24C14 -22 0 -23 -12 -24C-24 -25 -34 -24 -42 -25Z',
  // The polar bear: no hump, a higher rump and a long neck.
  claro: 'M-42 -25C-51 -27 -57 -33 -57 -42C-57 -53 -48 -61 -36 -62C-24 -63 -12 -59 0 -58C10 -57 18 -58 26 -57C34 -56 41 -55.5 47 -54C47 -56.5 49 -58 51 -57C53 -56.3 53 -54 52 -52.3C56 -50 60 -47 65 -44.5C67.5 -43.3 67.3 -40.3 65 -39.8C60 -38.8 55 -38.3 51 -38.8C44 -39.2 37 -34.5 31 -28C29 -26 27 -25 25 -24C14 -22 0 -23 -12 -24C-24 -25 -34 -24 -42 -25Z',
}

function Silueta() {
  const [tema] = useTema()
  return (
    <>
      {PATAS.map((d) => (
        <path key={d} d={d} />
      ))}
      <path d={CUERPO[tema]} />
    </>
  )
}

/** The bear of the theme, on its own, feet on the lower edge. The simple view goes without it. */
export function Oso() {
  const [vista] = useVista()
  if (vista === 'simple') return null
  return (
    <svg className="oso" viewBox="-60 -66 130 66" aria-hidden="true">
      <Silueta />
    </svg>
  )
}

const puntos = (p: Punto[]) => p.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ')

// Half a pine, from the tip down, in shares of its height.
const PINO: Punto[] = [[0, -1], [0.09, -0.74], [0.038, -0.755], [0.144, -0.5], [0.06, -0.515], [0.2, -0.24], [0.024, -0.22], [0.024, 0]]
const pino = (x: number, y: number, alto: number) =>
  puntos([...PINO, ...PINO.slice(1).reverse().map(([a, b]): Punto => [-a, b])].map(([a, b]): Punto => [x + a * alto, y + b * alto]))

// Each pine: where it stands and its height. Under the line, y counts from where the expenses end.
const ORILLA: Punto[] = [[-298, 74], [-272, 96], [-259, 52], [-233, 100], [-214, 63], [-196, 84], [209, 58], [236, 92], [250, 70], [275, 104], [289, 50], [316, 81]]
const BOSQUE = [
  [-233, 74, 52], [-190, 88, 61], [-156, 69, 46], [-112, 83, 58], [-79, 72, 63], [-44, 90, 49], [2, 70, 60], [35, 86, 45], [79, 74, 57], [110, 89, 64], [152, 68, 50], [186, 80, 55], [229, 73, 47],
  [-262, 172, 72], [-205, 204, 85], [-170, 166, 63], [-120, 196, 80], [-83, 210, 70], [-30, 175, 86], [11, 201, 66], [48, 168, 78], [101, 212, 84], [138, 180, 68], [189, 198, 88], [226, 170, 74],
]

/** The month as a drawing, on a coloured field from the line down that runs past both sides. */
export function Dibujo({ m, fondo, titulo }: { m: ReturnType<typeof masa>; fondo: number; titulo: string }) {
  const [tema] = useTema()
  const recorte = useId()
  const polar = tema === 'claro'
  const asoma = m.alto > 0
  const cima = (polar ? -184 : -233) * m.alto
  return (
    <svg className="habitat-dibujo" role="img" aria-label={titulo} viewBox={`-400 -300 720 ${300 + fondo}`}>
      <circle className="d-astro" cx={polar ? 150 : 140} cy={polar ? -170 : -206} r="115" />
      <rect className="d-campo" x="-4400" y="0" width="9000" height={fondo + 2} />
      {polar ? (
        <polygon className="d-astro" points={asoma ? '226,0 250,-34 284,-40 302,-14 320,0' : '164,0 184,-18 288,-24 310,0'} />
      ) : (
        ORILLA.map(([x, alto]) => <polygon key={x} className="d-campo" points={pino(x, 2, alto)} />)
      )}
      {asoma && (
        <g transform={`scale(1 ${m.alto})`}>
          <polygon className="d-cima" points={puntos((polar ? POLAR : GRIZZLY).arriba)} />
          <polygon
            className="d-sombra"
            points={polar ? '-50,-182 -80,-142 -112,-72 -150,-52 -172,0 -88,0 -54,-82 -28,-120' : '-44,-232 -66,-206 -118,-112 -150,-92 -216,0 -104,0 -70,-84 -40,-112 -14,-176'}
          />
          <polygon className="d-media" points={polar ? '54,-187 38,-112 70,-60 58,0 110,0 98,-72 82,-124' : '48,-236 26,-150 66,-92 50,0 112,0 96,-88 74,-160'} />
        </g>
      )}
      <polygon className="d-gastos" points={puntos(m.gastos)} />
      <polygon className="d-costo" points={puntos(m.costo)} />
      {!polar && (
        <>
          <clipPath id={recorte}>
            <polygon points={puntos(m.costo)} />
          </clipPath>
          <g clipPath={`url(#${recorte})`}>
            {BOSQUE.map(([x, y, alto]) => (
              <polygon key={x} className="d-gastos" points={pino(x, m.corte + y, alto)} />
            ))}
          </g>
        </>
      )}
      {/* A month at a loss leaves the bear without its summit: on a floe, or on the ground. */}
      <g className="d-oso" transform={`translate(${asoma || !polar ? 2 : 236} ${asoma || !polar ? cima : -20}) rotate(${asoma ? -2 : 0}) scale(0.78)`}>
        <Silueta />
      </g>
    </svg>
  )
}

const DEDOS = [[-22, -21, 4.4, 5.8], [-11, -28, 5.2, 6.8], [1, -31, 5.4, 7], [13, -28, 5.2, 6.8], [23, -21, 4.8, 6.2]]

/** Four steps to the right: the hind paw of the landing's trail. */
export const Huellas = () => (
  <svg className="huellas" viewBox="0 0 150 54" aria-hidden="true">
    {[22, 56, 90, 124].map((x, i) => (
      <g key={x} transform={`translate(${x} ${i % 2 ? 38 : 14}) rotate(${i % 2 ? 84 : 96}) scale(${i % 2 ? 0.36 : -0.36} 0.36)`}>
        <path d="M-22 -4C-22 -12 -8 -10 0 -10C10 -10 23 -13 23 -3C23 14 12 34 1 36C-9 36 -21 16 -22 -4Z" />
        {DEDOS.map(([cx, cy, rx, ry]) => (
          <ellipse key={cx} cx={cx} cy={cy} rx={rx} ry={ry} />
        ))}
      </g>
    ))}
  </svg>
)
