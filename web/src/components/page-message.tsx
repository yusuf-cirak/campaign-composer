import { type ReactNode, useEffect, useRef } from 'react'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from './ui/empty'

type Props = { title: string; description: string; children?: ReactNode }

export function PageMessage({ title, description, children }: Props) {
  const heading = useRef<HTMLHeadingElement>(null)

  // The message replaces a screen that was at work: a screen reader hears it only through the focus.
  useEffect(() => {
    if (document.activeElement?.matches('body, main'))
      heading.current?.focus({ preventScroll: true })
  }, [])

  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle className="text-2xl font-semibold text-balance">
          <h1 ref={heading} tabIndex={-1} className="outline-none">
            {title}
          </h1>
        </EmptyTitle>
        <EmptyDescription className="text-base">{description}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>{children}</EmptyContent>
    </Empty>
  )
}
