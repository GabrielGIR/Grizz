import { motion, useInView, useReducedMotion } from 'motion/react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'

export const EASE = [0.22, 1, 0.36, 1] as const

const variants = (delay: number) => ({
  hidden: { opacity: 0, y: 24, transition: { duration: 0 } },
  shown: { opacity: 1, y: 0, transition: { duration: 0.8, ease: EASE, delay } },
  // Reached by keyboard while hidden: in place at once, so the focus is never on something invisible.
  focused: { opacity: 1, y: 0, transition: { duration: 0 } },
})

/**
 * Rises into place once, when it enters the screen. The prerendered HTML is visible:
 * only what is still below the screen at hydration is hidden, before it can be seen.
 * With reduced motion nothing is hidden. Focus reaching a hidden block shows it at once, so focus is never invisible.
 */
export function Reveal({ children, delay = 0, className }: { children: ReactNode; delay?: number; className?: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const [state, setState] = useState<'shown' | 'hidden' | 'focused'>('shown')
  const seen = useInView(ref, { once: true, amount: 0.15 })
  const reduce = useReducedMotion()

  useLayoutEffect(() => {
    const el = ref.current
    if (!reduce && el && el.getBoundingClientRect().top > window.innerHeight) setState('hidden')
  }, [reduce])

  useEffect(() => {
    if (seen) setState((s) => (s === 'hidden' ? 'shown' : s))
  }, [seen])

  return (
    <motion.div
      ref={ref}
      className={className}
      initial={false}
      animate={state}
      variants={variants(delay)}
      onFocusCapture={() => setState((s) => (s === 'hidden' ? 'focused' : s))}
    >
      {children}
    </motion.div>
  )
}
