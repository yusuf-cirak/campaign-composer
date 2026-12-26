import { OctagonXIcon, TriangleAlertIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

type Props = { tone: 'warning' | 'error'; title: string; children: ReactNode }

export function Notice({ tone, title, children }: Props) {
  const Icon = tone === 'error' ? OctagonXIcon : TriangleAlertIcon
  return (
    <div
      className={cn(
        'grid grid-cols-[1.25rem_minmax(0,1fr)] gap-2.5 rounded-lg border-[1.5px] bg-background p-3',
        tone === 'error' ? 'border-destructive' : 'border-foreground',
      )}
    >
      <Icon aria-hidden="true" className={cn('mt-0.5 size-5', tone === 'error' && 'text-destructive')} />
      <div className="grid min-w-0 justify-items-start gap-2.5 wrap-anywhere">
        <p className="font-semibold">{title}</p>
        {children}
      </div>
    </div>
  )
}

export function Placeholder({ children }: { children: ReactNode }) {
  return (
    <div className="grid justify-items-start gap-3 rounded-xl border-[1.5px] border-dashed border-input px-4 py-5 text-muted-foreground">
      {children}
    </div>
  )
}
