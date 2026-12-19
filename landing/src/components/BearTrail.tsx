import { motion, useReducedMotion } from 'motion/react'
import { useEffect, useRef, useState } from 'react'

type Print = { x: number; y: number; angle: number }
type Step = { side: number; front: Print; hind: Print }
type Shape = { pad: string; toes: number[][] }

// Paws drawn toes-up in a ~60-unit box. Toe 0 is the small inner toe of a right paw.
const FRONT: Shape = {
  pad: 'M -30 8 C -30 -2 -14 1 0 1 C 14 1 30 -2 30 8 C 30 22 15 28 0 28 C -15 28 -30 22 -30 8 Z',
  toes: [[-27, -10, 4.6, 6], [-14, -17, 5.6, 7], [0, -20, 5.8, 7.4], [14, -17, 5.6, 7], [27, -10, 5.2, 6.6]],
}
const HIND: Shape = {
  pad: 'M -22 -4 C -22 -12 -8 -10 0 -10 C 10 -10 23 -13 23 -3 C 23 14 12 34 1 36 C -9 36 -21 16 -22 -4 Z',
  toes: [[-22, -21, 4.4, 5.8], [-11, -28, 5.2, 6.8], [1, -31, 5.4, 7], [13, -28, 5.2, 6.8], [23, -21, 4.8, 6.2]],
}

// Same math as the check script (check-trail.mjs): a walk left to right across the band.
function trailLayout(width: number, height: number, size: number): Step[] {
  const stride = size * 2.3
  const count = Math.max(2, Math.floor((width + size) / stride))
  const startX = (width - (count - 1) * stride - size * 1.2) / 2
  const gauge = size * 0.42
  const steps: Step[] = []
  for (let i = 0; i < count; i++) {
    const side = i % 2 === 0 ? -1 : 1
    const x = startX + i * stride
    const y = height / 2 + side * gauge + Math.sin(i * 0.55) * size * 0.25
    const turn = Math.sin(i * 12.9898) * 5
    steps.push({ side, front: { x, y, angle: 90 + turn }, hind: { x: x + size * 1.2, y: y + side * 2, angle: 90 + turn * 0.6 } })
  }
  return steps
}

// Each step fades in, stays for `life` steps, then is covered over about 1.8s.
function trailTiming(count: number, interval: number, pause: number, life: number) {
  const cycle = count * interval + pause
  const visible = Math.min(life, count - 1) * interval
  const tIn = Math.min(0.35, interval) / cycle
  const tHold = Math.max(tIn, visible / cycle)
  const tOut = Math.min((visible + 1.8) / cycle, 0.999)
  return { cycle, times: [0, tIn, tHold, tOut, 1] }
}

function Paw({ shape, print, side, scale }: { shape: Shape; print: Print; side: number; scale: number }) {
  // Mirror the left paws and turn the toes slightly inward, as bears walk.
  const angle = print.angle - side * 6
  return (
    <g transform={`translate(${print.x} ${print.y}) rotate(${angle}) scale(${side * scale} ${scale})`}>
      <path d={shape.pad} />
      {shape.toes.map(([cx, cy, rx, ry], i) => (
        <ellipse key={i} cx={cx} cy={cy} rx={rx} ry={ry} />
      ))}
    </g>
  )
}

// A black or polar bear seen from the side, facing right, feet on y = 0, about 110 units long.
// Legs are separate so they can swing; the near and far legs of each pair move in opposite phase.
export const BODY =
  'M-52 -26C-56 -40 -46 -52 -30 -54C-14 -57 -2 -64 10 -62C20 -61 26 -56 30 -52L33 -59C35 -62 39 -61 39 -57L40 -52C45 -49 50 -45 54 -41C57 -39 56 -35 52 -35L44 -33C38 -30 30 -28 24 -24C10 -20 -20 -20 -40 -20C-48 -20 -51 -22 -52 -26Z'
export const LEGS: [number, string][] = [
  [-40, 'a'],
  [-34, 'b'],
  [12, 'b'],
  [18, 'a'],
]

function Bear({ x, y, scale, interval, walking }: { x: number; y: number; scale: number; interval: number; walking: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${scale})`} style={{ ['--paso' as string]: `${interval}s` }}>
      <g className={walking ? 'oso-cuerpo' : undefined}>
        {LEGS.map(([lx, pair]) => (
          <rect key={lx} className={walking ? `oso-pata ${pair}` : undefined} x={lx - 6} y={-30} width={12} height={30} rx={5} />
        ))}
        <path d={BODY} />
      </g>
    </g>
  )
}

/** A bear walks across the band and leaves its trail, which is slowly covered again. Still for reduced motion: the trail and the bear at its end. */
export function BearTrail({ interval = 0.62, pause = 3.2, life = 7 }: { interval?: number; pause?: number; life?: number }) {
  const ref = useRef<HTMLDivElement>(null)
  const [box, setBox] = useState({ w: 0, h: 0 })
  const still = useReducedMotion()

  useEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => setBox({ w: el.clientWidth, h: el.clientHeight })
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const size = box.w < 640 ? 20 : box.w < 1100 ? 24 : 28
  const steps = box.w > 0 && box.h > 0 ? trailLayout(box.w, box.h, size) : []
  const { cycle, times } = trailTiming(steps.length, interval, pause, life)
  const scale = size / 60

  // The bear walks from off the left edge to off the right, at one stride per step, and reaches each print as it appears.
  const bearScale = size / 25
  const margin = 60 * bearScale
  const stride = size * 2.3
  const lead = size * 2 // its hind feet are just ahead of the print being left
  const first = steps.length > 0 ? ((steps[0].front.x + lead + margin) / stride) * interval : 0
  const walk = ((box.w + 2 * margin) / stride) * interval
  const feet = box.h / 2 + size * 0.6

  return (
    <div ref={ref} className="trail" aria-hidden="true">
      {steps.length > 0 ? (
        <svg width={box.w} height={box.h} style={{ fill: 'var(--paw)', display: 'block' }}>
          {steps.map((step, i) => {
            const paws = (
              <>
                <Paw shape={FRONT} print={step.front} side={step.side} scale={scale} />
                <Paw shape={HIND} print={step.hind} side={step.side} scale={scale} />
              </>
            )
            if (still) {
              return (
                <g key={i} opacity={0.2 + 0.8 * (i / (steps.length - 1))}>
                  {paws}
                </g>
              )
            }
            return (
              <motion.g
                key={steps.length + '-' + i}
                initial={{ opacity: 0 }}
                animate={{ opacity: [0, 1, 1, 0, 0] }}
                transition={{ duration: cycle, times, delay: first + i * interval, repeat: Infinity, ease: 'easeInOut' }}
              >
                {paws}
              </motion.g>
            )
          })}
          {still ? (
            <Bear x={steps[steps.length - 1].hind.x + lead + size} y={feet} scale={bearScale} interval={interval} walking={false} />
          ) : (
            <motion.g
              key={'oso-' + box.w}
              initial={{ x: -margin }}
              animate={{ x: box.w + margin }}
              transition={{ duration: walk, ease: 'linear', repeat: Infinity, repeatDelay: Math.max(0, cycle - walk) }}
            >
              <Bear x={0} y={feet} scale={bearScale} interval={interval} walking />
            </motion.g>
          )}
        </svg>
      ) : null}
    </div>
  )
}
