import { useEffect, useRef } from 'react'

/**
 * Setup, run and result follow each other on one page, and the button that was pressed goes away.
 * Then the keyboard and the screen reader continue at the new heading.
 */
export function useHeadingFocus(step?: string) {
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    if (document.activeElement?.matches('body')) heading.current?.focus({ preventScroll: true })
  }, [step])
  return heading
}
