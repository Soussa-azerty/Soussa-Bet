import { useEffect, useRef, useState } from 'react'

const still = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false

/**
 * A number that eases (fast, then settling) from what it last showed to target over ms, starting from 0; under reduced
 * motion it is target at once. The jackpot cards count up to each refresh's amount with it.
 */
export function useCountUp(target: number, ms = 900): number {
  const [reduced] = useState(still)
  const [shown, setShown] = useState(0)
  const last = useRef(0)
  useEffect(() => {
    if (reduced) return
    const from = last.current
    let start = -1 // the first frame's time: frames and performance.now() needn't share a clock
    let frame = 0
    const tick = (now: number) => {
      if (start < 0) start = now
      const p = Math.min(1, Math.max(0, (now - start) / ms))
      last.current = Math.round(from + (target - from) * (1 - (1 - p) ** 3))
      setShown(last.current)
      if (p < 1) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [target, ms, reduced])
  return reduced ? target : shown
}
