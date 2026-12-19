import { StrictMode } from 'react'
import { MotionConfig } from 'motion/react'
import App from './App.tsx'

// The same tree for the prerender (entry-server.tsx) and the browser (main.tsx).
export function Root() {
  return (
    <StrictMode>
      <MotionConfig reducedMotion="user">
        <App />
      </MotionConfig>
    </StrictMode>
  )
}
