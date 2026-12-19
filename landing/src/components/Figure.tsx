import { animate, useInView, useReducedMotion } from 'motion/react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { EASE } from './Reveal'

/**
 * A number that counts up from 0 when seen, and from its last value when it changes.
 * The prerendered HTML carries the real value; it drops to 0 at hydration only while still below the screen.
 */
export function Figure({ value, format, className }: { value: number; format: (n: number) => string; className?: string }) {
  const ref = useRef<HTMLSpanElement>(null)
  const seen = useInView(ref, { once: true, amount: 0.6 })
  const reduced = useReducedMotion()
  const [shown, setShown] = useState(value)
  const current = useRef(value)

  useLayoutEffect(() => {
    const el = ref.current
    if (reduced || !el || el.getBoundingClientRect().top <= window.innerHeight) return
    current.current = 0
    setShown(0)
  }, []) // once, at hydration

  useEffect(() => {
    if (!seen) return
    if (reduced) {
      current.current = value
      setShown(value)
      return
    }
    const controls = animate(current.current, value, {
      duration: 1.2,
      ease: EASE,
      onUpdate: (v) => {
        current.current = v
        setShown(v)
      },
    })
    return () => controls.stop()
  }, [seen, value, reduced])

  return (
    <span ref={ref} className={className}>
      <span aria-hidden="true">{format(shown)}</span>
      <span className="sr-only">{format(value)}</span>
    </span>
  )
}
