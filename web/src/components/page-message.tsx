import type { ReactNode } from 'react'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from './ui/empty'

type Props = { title: string; description: string; children?: ReactNode }

export function PageMessage({ title, description, children }: Props) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle className="text-2xl font-semibold text-balance">
          <h1>{title}</h1>
        </EmptyTitle>
        <EmptyDescription className="text-base">{description}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>{children}</EmptyContent>
    </Empty>
  )
}
