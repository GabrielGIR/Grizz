import { motion, useTransform } from 'motion/react'
import type { MotionValue } from 'motion/react'
import { useLive } from '../theme'

// Each bear's habitat, drawn instead of photographed. Dark, the black bear: ridges of pines at night, mist between them.
// Light, the polar bear: no trees, only ice, from jagged peaks far away to a soft snow drift in front.
// Each ridge is its own composited layer, so the scroll parallax repaints nothing; only the thin mist bands repaint as they drift.
// Generated from a fixed seed, so the prerendered HTML and the browser draw the same forest.

export const W = 1600
export const H = 1000

export function random(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const r = Math.round

// One pine: an apex, drooping tiers on both sides, a short trunk. Drawn clockwise, like the ground, so they fill as one shape.
export function pine(x: number, ground: number, h: number, rand: () => number) {
  const top = ground - h
  const tiers = Math.max(3, Math.min(7, r(h / 45)))
  const w = h * (0.19 + rand() * 0.07)
  const step = (h * 0.86) / tiers
  const right: number[][] = []
  const left: number[][] = []
  for (let t = 1; t <= tiers; t++) {
    const y = top + step * t
    const wr = w * (t / tiers) * (0.8 + rand() * 0.35)
    const wl = w * (t / tiers) * (0.8 + rand() * 0.35)
    right.push([x + wr, y])
    left.push([x - wl, y])
    if (t < tiers) {
      right.push([x + wr * 0.4, y - step * 0.3])
      left.push([x - wl * 0.4, y - step * 0.3])
    }
  }
  const trunk = Math.max(2, w * 0.07)
  const points = [[x + (rand() - 0.5) * w * 0.1, top], ...right, [x + trunk, ground + 8], [x - trunk, ground + 8], ...left.reverse()]
  // After M, bare pairs are implicit line-tos: shorter HTML.
  return 'M' + points.map(([px, py]) => `${r(px)} ${r(py)}`).join(' ') + 'Z'
}

// from and to widen a ridge past one screen (the trailer walks along it); the defaults draw the hero's.
type Ridge = { base: number; amp: number; hMin: number; hMax: number; gap: number; clear?: number; from?: number; to?: number }

export function ridge({ base, amp, hMin, hMax, gap, clear = 0, from = 0, to = W }: Ridge, rand: () => number) {
  const phase = rand() * 6.28
  const ground = (x: number) => base + amp * Math.sin(x / 260 + phase) + amp * 0.45 * Math.sin(x / 97 + phase * 2)
  let d = `M${from} ${H}`
  for (let x = from; x <= to; x += 40) d += ` ${x} ${r(ground(x))}`
  d += ` ${to} ${H}Z`
  for (let x = from - gap * rand(); x < to + gap; x += gap * (0.55 + rand() * 0.9)) {
    const h = hMin + (hMax - hMin) * rand()
    if (Math.abs(x - W / 2) < clear) continue
    d += pine(x, ground(x), h, rand)
  }
  return d
}

// A band of mist that repeats every W, drawn twice as wide so it can drift one period and loop seamlessly.
export function mist(top: number, depth: number, rand: () => number, from = 0, to = 2 * W) {
  const k = [2, 3, 5].map((n) => [n, rand() * 6.28])
  const edge = (x: number, y: number, a: number) => y + k.reduce((s, [n, p], i) => s + (a / (i + 1)) * Math.sin(((2 * Math.PI * n) / W) * x + p), 0)
  const upper: string[] = []
  const lower: string[] = []
  for (let x = from; x <= to; x += 50) {
    upper.push(`${x} ${r(edge(x, top, 22))}`)
    lower.push(`${x} ${r(edge(x, top + depth, 10))}`)
  }
  return 'M' + upper.join(' ') + ' ' + lower.reverse().join(' ') + 'Z'
}

// A ridge of ice: random heights at random steps make the jagged outline. jag shrinks toward the viewer, so the front is a drift.
type Ice = { base: number; amp: number; jag: number; step: number; from?: number; to?: number }

export function ice({ base, amp, jag, step, from = 0, to = W }: Ice, rand: () => number) {
  const phase = rand() * 6.28
  let d = `M${from} ${H}`
  for (let x = from; x < to + step; x += step * (0.6 + rand() * 0.8)) {
    d += ` ${r(Math.min(x, to))} ${r(base + amp * Math.sin(x / 300 + phase) - rand() * jag)}`
  }
  return d + ` ${to} ${H}Z`
}

type Layer = { kind: 'ridge' | 'mist'; d: string; shift: number }

// shift: how far the layer trails the scroll, in % of its height. The far ones trail the most, so they look far.
function forest(seed: number): Layer[] {
  const rand = random(seed)
  return [
    { kind: 'ridge', d: ridge({ base: 560, amp: 30, hMin: 50, hMax: 115, gap: 15 }, rand), shift: 20 },
    { kind: 'mist', d: mist(535, 70, rand), shift: 17 },
    { kind: 'ridge', d: ridge({ base: 650, amp: 36, hMin: 90, hMax: 200, gap: 24 }, rand), shift: 14 },
    { kind: 'mist', d: mist(640, 80, rand), shift: 11 },
    { kind: 'ridge', d: ridge({ base: 770, amp: 30, hMin: 170, hMax: 340, gap: 46 }, rand), shift: 7 },
    { kind: 'mist', d: mist(770, 90, rand), shift: 4 },
    { kind: 'ridge', d: ridge({ base: 930, amp: 24, hMin: 420, hMax: 680, gap: 150, clear: 420 }, rand), shift: 0 },
  ]
}

// Same depths as the forest, so both scenes move alike.
function polar(seed: number): Layer[] {
  const rand = random(seed)
  return [
    { kind: 'ridge', d: ice({ base: 540, amp: 40, jag: 150, step: 60 }, rand), shift: 20 },
    { kind: 'mist', d: mist(545, 60, rand), shift: 17 },
    { kind: 'ridge', d: ice({ base: 650, amp: 30, jag: 70, step: 45 }, rand), shift: 14 },
    { kind: 'mist', d: mist(655, 70, rand), shift: 11 },
    { kind: 'ridge', d: ice({ base: 770, amp: 20, jag: 26, step: 70 }, rand), shift: 7 },
    { kind: 'mist', d: mist(775, 80, rand), shift: 4 },
    { kind: 'ridge', d: ice({ base: 900, amp: 18, jag: 8, step: 140 }, rand), shift: 0 },
  ]
}

// The moon, or the sun in light, sits clear of each block's headline.
const SCENES = {
  hero: { oscuro: forest(7), claro: polar(7), sky: [1090, 220] },
}

const LABEL = {
  oscuro: 'Bosque de pinos de noche, con niebla entre las laderas.',
  claro: 'Picos de hielo y bancos de nieve bajo un cielo blanco, con bruma entre ellos.',
}

function Layer({ layer, index, progress, live }: { layer: Layer; index: number; progress: MotionValue<number>; live: boolean }) {
  const y = useTransform(progress, (p) => `${p * layer.shift}%`)
  return (
    <motion.div className="capa" style={live ? { y, ['--i' as string]: index } : { ['--i' as string]: index }}>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMax slice">
        {layer.kind === 'ridge' ? (
          <path d={layer.d} className={`cresta-${index / 2 + 1}`} />
        ) : (
          <g className="niebla">
            <path d={layer.d} />
          </g>
        )}
      </svg>
    </motion.div>
  )
}

/** progress: 0 at rest; the layers trail it by their depth, and stay still with reduced motion. Both scenes are rendered; the CSS shows the one of <html data-tema>, so the prerendered page is right before React runs. */
export function Forest({ name, progress }: { name: keyof typeof SCENES; progress: MotionValue<number> }) {
  const sky = useTransform(progress, (p) => `${p * 24}%`)
  const live = useLive()
  const [cx, cy] = SCENES[name].sky
  return (['claro', 'oscuro'] as const).map((tema) => (
    <div key={tema} className={`bosque bosque-${name} bosque-${tema}`} role="img" aria-label={LABEL[tema]}>
      <motion.div className="capa" style={live ? { y: sky } : undefined}>
        <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMax slice">
          <circle cx={cx} cy={cy} r={tema === 'claro' ? 56 : 34} className="astro" />
        </svg>
      </motion.div>
      {SCENES[name][tema].map((layer, i) => (
        <Layer key={i} layer={layer} index={i} progress={progress} live={live} />
      ))}
    </div>
  ))
}
