import type { ReactNode } from 'react'
import type { Result } from '@/api/scenario'
import { cn } from '@/lib/utils'

/** Each result has its own shape, so they stay apart without colour (D49). */
const shapes: Record<Result | 'open', ReactNode> = {
  kept: (
    <>
      <circle cx="10" cy="10" r="8.5" fill="currentColor" />
      <path stroke="white" d="m6.3 10.4 2.6 2.6 4.9-5.6" />
    </>
  ),
  broken: (
    <>
      <path fill="currentColor" d="M6.7 2h6.6L18 6.7v6.6L13.3 18H6.7L2 13.3V6.7z" />
      <path stroke="white" d="m7.3 7.3 5.4 5.4m0-5.4-5.4 5.4" />
    </>
  ),
  untested: (
    <>
      <circle cx="10" cy="10" r="8" strokeDasharray="3 3" />
      <path d="M6.5 10h7" />
    </>
  ),
  known_limit: (
    <>
      <path d="M10 1.5 18.5 10 10 18.5 1.5 10z" />
      <path d="M10 6.3v4.4m0 2.6v.1" />
    </>
  ),
  open: <circle cx="10" cy="10" r="8" />,
}

export function ResultMark({ result, className }: { result: Result | 'open'; className?: string }) {
  return (
    <svg
      aria-hidden="true"
      data-mark={result}
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={cn(
        'size-5 shrink-0',
        result === 'broken' && 'text-failed',
        result === 'open' && 'text-input',
        className,
      )}
    >
      {shapes[result]}
    </svg>
  )
}
