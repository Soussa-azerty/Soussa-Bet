import { useRef, type PointerEvent } from 'react'

type Drag = { pointerId: number; start: number; cross: number; last: number; lastTime: number; velocity: number; dragging: boolean }

/**
 * A finger or mouse drag along one axis, for sheets and drawers. Spread the handlers on the element that drags.
 * Nothing happens until the pointer has moved 8px along the axis, so taps and clicks inside still work; a move across
 * the axis first abandons it. Then `onMove` gets the offset from the start on every move, and `onRelease` where the drag
 * would come to rest: the offset plus how far the flick carries it (Apple's projection with 0.998 deceleration:
 * velocity in px/ms × 0.998 / 0.002).
 */
export function useDrag(axis: 'x' | 'y', onMove: (offset: number) => void, onRelease: (landing: number) => void) {
  const drag = useRef<Drag | null>(null)
  const along = (event: PointerEvent) => (axis === 'x' ? [event.clientX, event.clientY] : [event.clientY, event.clientX]) as [number, number]

  const end = (event: PointerEvent) => {
    const d = drag.current
    if (d?.pointerId !== event.pointerId) return
    drag.current = null
    if (!d.dragging) return
    const velocity = event.timeStamp - d.lastTime > 100 ? 0 : d.velocity // the pointer stopped before letting go
    onRelease(d.last - d.start + velocity * 499)
  }

  return {
    onPointerDown(event: PointerEvent<HTMLElement>) {
      // A second finger mid-drag would make it jump; text fields keep their own drag (selecting text).
      if (drag.current || (event.target as Element).closest('input, select, textarea')) return
      const [main, cross] = along(event)
      drag.current = { pointerId: event.pointerId, start: main, cross, last: main, lastTime: event.timeStamp, velocity: 0, dragging: false }
    },
    onPointerMove(event: PointerEvent<HTMLElement>) {
      const d = drag.current
      if (d?.pointerId !== event.pointerId) return
      const [main, cross] = along(event)
      if (!d.dragging) {
        const moved = Math.abs(main - d.start)
        const across = Math.abs(cross - d.cross)
        if (moved < 8 && across < 8) return
        if (across > moved) {
          drag.current = null
          return
        }
        d.dragging = true
        // Captured only now: capturing on pointerdown would send a tap's click to this element instead of the button under it.
        event.currentTarget.setPointerCapture(event.pointerId)
      }
      d.velocity = (main - d.last) / Math.max(1, event.timeStamp - d.lastTime)
      d.last = main
      d.lastTime = event.timeStamp
      onMove(main - d.start)
    },
    onPointerUp: end,
    onPointerCancel: end,
  }
}
