import { type RefObject, useEffect, useLayoutEffect, useRef } from 'react'

const SCROLL_KEYS = new Set(['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', ' '])

/**
 * Keeps the end of the text being written on screen when the page itself scrolls. Stops for good
 * once the reader scrolls (D50). `progress` changes with every bit of new text.
 */
export function useFollowWriting(
  active: RefObject<HTMLElement | null>,
  footer: RefObject<HTMLElement | null>,
  progress: number,
) {
  const following = useRef(true)

  useEffect(() => {
    const stop = () => {
      following.current = false
    }
    const stopOnKey = (event: KeyboardEvent) => {
      if (SCROLL_KEYS.has(event.key)) stop()
    }
    // A press on the page scrollbar targets the root element itself.
    const stopOnScrollbar = (event: PointerEvent) => {
      if (event.target === document.documentElement) stop()
    }
    addEventListener('wheel', stop, { passive: true })
    addEventListener('touchmove', stop, { passive: true })
    addEventListener('keydown', stopOnKey)
    addEventListener('pointerdown', stopOnScrollbar)
    return () => {
      removeEventListener('wheel', stop)
      removeEventListener('touchmove', stop)
      removeEventListener('keydown', stopOnKey)
      removeEventListener('pointerdown', stopOnScrollbar)
    }
  }, [])

  useLayoutEffect(() => {
    if (!following.current || !active.current || progress === 0) return
    const limit = innerHeight - (footer.current?.offsetHeight ?? 0) - 12
    const hidden = active.current.getBoundingClientRect().bottom - limit
    if (hidden > 0) scrollBy({ top: hidden, behavior: 'instant' })
  }, [active, footer, progress])
}
