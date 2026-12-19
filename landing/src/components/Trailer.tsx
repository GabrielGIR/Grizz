import { motion, useMotionValue, useScroll, useSpring, useTransform } from 'motion/react'
import type { MotionValue } from 'motion/react'
import { useLayoutEffect, useRef, useState } from 'react'
import { BODY, LEGS } from './BearTrail'
import { H, W, ice, mist, pine, random, ridge } from './Forest'

// "Sin letra chica" as a trailer. The bear walks its habitat and the camera follows it sideways while the page scrolls.
// The rules pass as title cards. Each card change is a wipe: a tree (a pillar of ice, in light) passing right in front of the lens.
// At the end the camera stops and the bear climbs a knoll in front of the moon (the sun, in light), under the title again.
// It keeps the taste-skill scene contract (references/scenes.md): a sticky stage held for five screens, native scroll,
// and .is-rest, the finished composition, for reduced motion and for the prerendered page.

// Units: the stage is H (1000) tall, and its width follows the screen.
const D = 3200 // how far the bear walks
const BEAR = -120 // where it walks, from the centre of the screen
const KNOLL = D + BEAR // where it stops
// shortcut: screens wider than 2.6:1 (32:9 monitors) show bare sky past the drawn world at the sides; raise HALF if they matter.
const HALF = 1300 // half of the widest screen the world is drawn for: an aspect of 2.6
const STRIDE = D / 21 // a whole number of strides, so it stops standing square
const SIZE = 1.8 // the bear is about 200 long

// The camera walks with the bear, then slows to a stop as it tops the knoll.
const SLOW = 0.74
const STOP = 0.88
const SPEED = D / (SLOW + (STOP - SLOW) / 2)
function travel(p: number) {
  if (p <= SLOW) return SPEED * p
  if (p >= STOP) return D
  const t = p - SLOW
  return SPEED * (SLOW + t - (t * t) / (2 * (STOP - SLOW)))
}

const ground = (x: number) => 880 + 7 * Math.sin(x / 140) - 230 * Math.exp(-(((x - KNOLL) / 320) ** 2))
const stride = (p: number) => Math.sin((travel(p) / STRIDE) * 2 * Math.PI)

// A cut is a near trunk crossing the screen in SWEEP of the scroll, centred at the cut. TRUNK is its width, in % of the screen.
const CUTS = [0.07, 0.175, 0.28, 0.385, 0.49, 0.595, 0.72]
const SWEEP = 0.03
const TRUNK = 16
const trunkAt = (k: number, p: number) => 50 - ((p - CUTS[k]) / SWEEP) * (100 + TRUNK)
const pct = (v: number) => Math.min(100, Math.max(0, v))

// Card k shows right of the trunk that brings it in, and left of the trunk that takes it away.
function clip(k: number, p: number) {
  const left = k > 0 ? pct(trunkAt(k - 1, p) + TRUNK / 2) : 0
  const right = k < CUTS.length ? pct(100 - trunkAt(k, p) + TRUNK / 2) : 0
  return `inset(0 ${right}% 0 ${left}%)`
}

const REGLAS: [string, string][] = [
  ['30 días gratis.', 'Con todo lo de Pro y sin tarjeta.'],
  ['El precio es el final.', 'Sin IVA aparte. Pagás en pesos, al dólar oficial del día.'],
  ['Sin débito automático.', 'Pagás por transferencia o con un link de Mercado Pago, cuando decidís seguir.'],
  ['Ningún precio cambia solo.', 'Cada aumento se muestra antes y se aplica cuando confirmás.'],
  ['Dos dólares en cada venta.', 'El oficial y el blue del día en que vendiste.'],
  ['Tus datos son tuyos.', 'Los exportás en CSV en cualquier plan, aunque dejes de pagar.'],
]

// f: how fast a layer passes, against the ground the bear walks on (1). The world is drawn as wide as the walk needs.
type Layer = { f: number; d: string; mist?: boolean }
const span = (f: number) => ({ from: -HALF, to: Math.ceil(f * D) + HALF })
const band = (top: number, depth: number, f: number, rand: () => number) => mist(top, depth, rand, -HALF, span(f).to + W)

// The ground the bear walks on: low pines, and a clearing around the knoll so the moon shows behind it.
function floor(rand: () => number, pines: boolean) {
  const { from, to } = span(1)
  let d = `M${from} ${H}`
  for (let x = from; x <= to; x += 30) d += ` ${x} ${Math.round(ground(x))}`
  d += ` ${to} ${H}Z`
  if (pines) {
    for (let x = from + rand() * 200; x < to; x += 220 + rand() * 280) {
      if (Math.abs(x - KNOLL) < 560) continue
      d += pine(x, ground(x), 200 + rand() * 160, rand)
    }
  }
  return d
}

function forest(seed: number): Layer[] {
  const rand = random(seed)
  return [
    { f: 0.08, d: ridge({ base: 700, amp: 22, hMin: 40, hMax: 100, gap: 20, ...span(0.08) }, rand) },
    { f: 0.14, d: band(690, 60, 0.14, rand), mist: true },
    { f: 0.24, d: ridge({ base: 760, amp: 26, hMin: 70, hMax: 170, gap: 30, ...span(0.24) }, rand) },
    { f: 0.34, d: band(758, 70, 0.34, rand), mist: true },
    { f: 0.5, d: ridge({ base: 830, amp: 22, hMin: 130, hMax: 250, gap: 50, ...span(0.5) }, rand) },
    { f: 0.7, d: band(826, 80, 0.7, rand), mist: true },
    { f: 1, d: floor(rand, true) },
  ]
}

function polar(seed: number): Layer[] {
  const rand = random(seed)
  return [
    { f: 0.08, d: ice({ base: 700, amp: 30, jag: 140, step: 60, ...span(0.08) }, rand) },
    { f: 0.14, d: band(695, 60, 0.14, rand), mist: true },
    { f: 0.24, d: ice({ base: 765, amp: 24, jag: 70, step: 45, ...span(0.24) }, rand) },
    { f: 0.34, d: band(765, 70, 0.34, rand), mist: true },
    { f: 0.5, d: ice({ base: 830, amp: 18, jag: 26, step: 70, ...span(0.5) }, rand) },
    { f: 0.7, d: band(830, 80, 0.7, rand), mist: true },
    { f: 1, d: floor(rand, false) },
  ]
}

const WORLDS = { oscuro: forest(23), claro: polar(23) }

const LABEL = {
  oscuro: 'Un oso negro camina de noche por un bosque de pinos y se detiene en una loma, frente a la luna.',
  claro: 'Un oso polar camina por el hielo y se detiene en una loma de nieve, frente al sol.',
}

// The wipes, drawn in a 100 × 1000 box stretched to the trunk: a dark trunk with one broken branch, or a jagged pillar of ice.
function trunk(rand: () => number) {
  const a = 16 + rand() * 10
  const b = 84 - rand() * 10
  const left: string[] = []
  const right: string[] = []
  for (let y = -20; y <= 1020; y += 104) {
    const roots = 12 * Math.max(0, (y - 760) / 260) ** 2
    left.push(`${Math.round(a - roots + (rand() - 0.5) * 7)} ${y}`)
    right.push(`${Math.round(b + roots + (rand() - 0.5) * 7)} ${y}`)
  }
  const y = Math.round(220 + rand() * 360)
  const stub = rand() < 0.5 ? `M${a + 2} ${y} 0 ${y - 70} 0 ${y - 40} ${a + 2} ${y + 34}Z` : `M${b - 2} ${y} 100 ${y - 70} 100 ${y - 40} ${b - 2} ${y + 34}Z`
  return `M${left.join(' ')} ${right.reverse().join(' ')}Z${stub}`
}

function pillar(rand: () => number) {
  const breaks = [-20, Math.round(250 + rand() * 150), Math.round(600 + rand() * 150), 1020]
  const left = breaks.map((y) => [Math.round(8 + rand() * 14), y])
  const right = breaks.map((y) => [Math.round(78 + rand() * 14), y])
  const ridge = breaks.map((y) => [Math.round(52 + rand() * 14), y])
  const up = [...right].reverse()
  const path = (points: number[][]) => `M${points.map((pt) => pt.join(' ')).join(' ')}Z`
  return [path([...left, ...up]), path([...ridge, ...up])]
}

const WIPES = (() => {
  const rand = random(41)
  return CUTS.map(() => ({ oscuro: [trunk(rand)], claro: pillar(rand) }))
})()

function WorldLayer({ layer, i, p }: { layer: Layer; i: number; p: MotionValue<number> }) {
  const width = layer.f * D + 2 * HALF + (layer.mist ? W : 0)
  const transform = useTransform(p, (v) => `translateX(${(-HALF - layer.f * travel(v)) / 10}cqh)`)
  return (
    <motion.svg className="t-capa" viewBox={`${-HALF} 0 ${width} ${H}`} style={{ width: `${width / 10}cqh`, transform, ['--i' as string]: i }}>
      {layer.mist ? (
        <g className="niebla">
          <path d={layer.d} />
        </g>
      ) : (
        <path d={layer.d} className={`cresta-${i / 2 + 1}`} />
      )}
    </motion.svg>
  )
}

// The moon rises a little while the bear walks, and ends behind the knoll.
const MOON = { x: BEAR + 20, r: 110, from: 700, to: 560 }

function Moon({ p }: { p: MotionValue<number> }) {
  const transform = useTransform(p, (v) => {
    const t = Math.min(1, v / STOP)
    const y = MOON.from + (MOON.to - MOON.from) * (1 - (1 - t) ** 2)
    return `translate(${(MOON.x - MOON.r) / 10}cqh, ${(y - MOON.r) / 10}cqh)`
  })
  return (
    <motion.svg className="t-astro" viewBox={`0 0 ${2 * MOON.r} ${2 * MOON.r}`} style={{ width: `${MOON.r / 5}cqh`, height: `${MOON.r / 5}cqh`, transform }} aria-hidden="true">
      <circle cx={MOON.r} cy={MOON.r} r={MOON.r} />
    </motion.svg>
  )
}

// The bear stays put on the screen while the world moves: its feet follow the ground, its legs follow the distance walked,
// so it walks only while the page scrolls, and backwards when it scrolls back.
function Bear({ p }: { p: MotionValue<number> }) {
  const pose = useTransform(p, (v) => {
    const x = travel(v) + BEAR
    const tilt = (Math.atan((ground(x + 6) - ground(x - 6)) / 12) * 180) / Math.PI
    return `translate(${(BEAR - 62 * SIZE) / 10}cqh, ${(ground(x) - 72 * SIZE) / 10}cqh) rotate(${(tilt * 0.8).toFixed(2)}deg)`
  })
  const a = useTransform(p, (v) => `rotate(${(20 * stride(v)).toFixed(2)}deg)`)
  const b = useTransform(p, (v) => `rotate(${(-20 * stride(v)).toFixed(2)}deg)`)
  const bob = useTransform(p, (v) => `translateY(${(-2 * Math.abs(stride(v))).toFixed(2)}px)`)
  return (
    <motion.svg className="t-oso" viewBox="-62 -72 124 76" style={{ width: `${12.4 * SIZE}cqh`, height: `${7.6 * SIZE}cqh`, transform: pose }} aria-hidden="true">
      <motion.g style={{ transform: bob }}>
        {LEGS.map(([x, pair]) => (
          <motion.rect key={x} className="t-pata" x={x - 6} y={-30} width={12} height={30} rx={5} style={{ transform: pair === 'a' ? a : b }} />
        ))}
        <path d={BODY} />
      </motion.g>
    </motion.svg>
  )
}

function Wipe({ k, p }: { k: number; p: MotionValue<number> }) {
  const transform = useTransform(p, (v) => `translateX(${(trunkAt(k, v) - TRUNK / 2).toFixed(2)}cqw)`)
  return (
    <motion.div className="t-tronco" style={{ transform }}>
      {(['claro', 'oscuro'] as const).map((tema) => (
        <svg key={tema} className={`t-${tema}`} viewBox="0 0 100 1000" preserveAspectRatio="none">
          {WIPES[k][tema].map((d, i) => (
            <path key={i} d={d} className={i ? 't-cara' : undefined} />
          ))}
        </svg>
      ))}
    </motion.div>
  )
}

function Rule({ k, p, live, rule: [title, text] }: { k: number; p: MotionValue<number>; live: boolean; rule: [string, string] }) {
  const clipPath = useTransform(p, (v) => clip(k, v))
  return (
    <motion.li className="trailer-card" style={live ? { clipPath } : undefined}>
      <h3>{title}</h3>
      <p>{text}</p>
    </motion.li>
  )
}

export function Trailer() {
  const ref = useRef<HTMLElement>(null)
  const [live, setLive] = useState(false)
  const { scrollYProgress } = useScroll({ target: ref, offset: ['start start', 'end end'] })
  const smooth = useSpring(scrollYProgress, { stiffness: 170, damping: 32, restDelta: 0.0001 })
  // 1 is the finished composition: what reduced motion and the prerendered page show.
  const p = useMotionValue(1)
  const first = useTransform(p, (v) => clip(0, v))
  // The camera pushes in while the bear climbs, and is still pushing as the title lands.
  const zoom = useTransform(p, (v) => {
    const t = Math.min(1, Math.max(0, (v - SLOW) / (1 - SLOW)))
    return 1 + 0.12 * t * t * (3 - 2 * t)
  })
  const last = useTransform(p, (v) => clip(CUTS.length, v))

  useLayoutEffect(() => {
    const query = matchMedia('(prefers-reduced-motion: no-preference)')
    const update = () => setLive(query.matches)
    update()
    query.addEventListener('change', update)
    return () => query.removeEventListener('change', update)
  }, [])

  // Before paint, so the first live frame is already the scroll's.
  useLayoutEffect(() => {
    if (!live) {
      p.set(1)
      return
    }
    p.set(smooth.get())
    return smooth.on('change', (v) => p.set(v))
  }, [live, p, smooth])

  return (
    <section ref={ref} className={`scene trailer ${live ? 'is-live' : 'is-rest'}`} data-scene="trailer" aria-labelledby="reglas-t">
      <div className="scene-stage">
        <motion.div className="trailer-scenery" style={{ ['--z' as string]: zoom }}>
          <Moon p={p} />
          {(['claro', 'oscuro'] as const).map((tema) => (
            <div key={tema} className={`t-mundo t-${tema}`} role="img" aria-label={LABEL[tema]}>
              {WORLDS[tema].map((layer, i) => (
                <WorldLayer key={i} layer={layer} i={i} p={p} />
              ))}
            </div>
          ))}
          <Bear p={p} />
        </motion.div>
        {/* Remounted when it goes live or rests, so no clip is left behind on the cards. */}
        <div key={String(live)} className="trailer-cards">
          <motion.div className="trailer-card trailer-title" style={live ? { clipPath: first } : undefined}>
            <h2 id="reglas-t">Sin letra chica.</h2>
            <p>Las reglas de Grizz, dichas de entrada.</p>
          </motion.div>
          <ul className="trailer-rules">
            {REGLAS.map((rule, i) => (
              <Rule key={rule[0]} k={i + 1} p={p} live={live} rule={rule} />
            ))}
          </ul>
          <motion.p className="trailer-card trailer-fin" style={live ? { clipPath: last } : undefined} aria-hidden="true">
            Sin letra chica.
          </motion.p>
        </div>
        <div className="trailer-wipes" aria-hidden="true">
          {CUTS.map((_, k) => (
            <Wipe key={k} k={k} p={p} />
          ))}
        </div>
      </div>
    </section>
  )
}
