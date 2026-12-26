import type { ReactNode } from 'react'
import type { DeliveryStatus } from '@/lib/delivery'
import { cn } from '@/lib/utils'

/** Each status has its own shape and fill, so they stay apart without colour (D49). */
const marks: Record<DeliveryStatus, { color: string; shape: ReactNode }> = {
  delivered: {
    color: 'text-delivered',
    shape: (
      <>
        <circle cx="10" cy="10" r="8.5" fill="currentColor" />
        <path stroke="white" d="m4.8 10.3 2.5 2.5 4.5-5m-2 4.7.5.3 4.7-5" />
      </>
    ),
  },
  awaiting: {
    color: 'text-delivered',
    shape: (
      <>
        <circle cx="10" cy="10" r="8" />
        <path d="m6.5 10.3 2.5 2.5 4.5-5" />
      </>
    ),
  },
  pending: { color: 'text-muted-foreground', shape: <circle cx="10" cy="10" r="8" /> },
  retry: {
    color: 'text-muted-foreground',
    shape: <path d="M16.5 10a6.5 6.5 0 1 1-2-4.7m2-2.8V6H13" />,
  },
  skipped: {
    color: 'text-muted-foreground',
    shape: (
      <>
        <circle cx="10" cy="10" r="8" strokeDasharray="3 3" />
        <path d="M6.5 10h7" />
      </>
    ),
  },
  failed: {
    color: 'text-failed',
    shape: (
      <>
        <path fill="currentColor" d="M6.7 2h6.6L18 6.7v6.6L13.3 18H6.7L2 13.3V6.7z" />
        <path stroke="white" d="m7.3 7.3 5.4 5.4m0-5.4-5.4 5.4" />
      </>
    ),
  },
  unconfirmed: {
    color: 'text-unconfirmed',
    shape: (
      <>
        <path d="M10 1.5 18.5 10 10 18.5 1.5 10z" />
        <path d="M8.2 8.2c.2-2.2 3.8-2 3.6.1-.1 1.2-1.7 1.3-1.7 2.7m-.1 2.6v.1" />
      </>
    ),
  },
}

export function StatusMark({ status }: { status: DeliveryStatus }) {
  const { color, shape } = marks[status]
  return (
    <svg
      aria-hidden="true"
      data-mark={status}
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={cn('size-5 shrink-0', color)}
    >
      {shape}
    </svg>
  )
}

/** The bar's fill for this status, repeated in the list as its legend. */
export const StatusKey = ({ status }: { status: DeliveryStatus }) => (
  <span
    aria-hidden="true"
    data-status-fill={status}
    className="h-3.5 w-5.5 shrink-0 rounded-xs border border-foreground"
  />
)
