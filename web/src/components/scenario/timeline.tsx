import { TriangleAlertIcon } from 'lucide-react'
import { type ComponentProps, createContext, type ReactNode, type Ref, use } from 'react'
import { clock } from '@/lib/scenario-texts'
import { type Span, timeSteps } from '@/lib/scenario-timeline'
import { cn } from '@/lib/utils'

/** The length of the line in seconds. */
const Length = createContext(1)
const usePercent = () => {
  const length = use(Length)
  return (seconds: number) => `${Math.min(100, Math.max(0, (seconds / length) * 100))}%`
}

const columns = 'grid grid-cols-[10rem_1fr]'

type Props = { length: number; now?: number; ref?: Ref<HTMLElement>; children: ReactNode }

/** On a phone the line scrolls inside itself, the page does not. The names stay in sight. */
export function Timeline({ length, now, ref, children }: Props) {
  const step = timeSteps(length)
  const marks = Array.from({ length: Math.floor(length / step) + 1 }, (_, i) => i * step)
  return (
    <Length value={length}>
      <section
        ref={ref}
        tabIndex={0}
        aria-label="Zaman çizgisi"
        className="overflow-x-auto rounded-xl bg-card py-2 pr-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <div className="min-w-168">
          <div aria-hidden="true" className={cn(columns, 'text-sm text-muted-foreground tabular-nums')}>
            <span className="sticky left-0 z-20 bg-card" />
            <div className="relative h-6">
              {marks
                .filter((second) => second < length * 0.97)
                .map((second) => (
                  <span key={second} className="absolute" style={{ left: `${(second / length) * 100}%` }}>
                    {clock(second)}
                  </span>
                ))}
            </div>
          </div>
          <div className="relative">
            <ul>{children}</ul>
            {now === undefined ? null : (
              <div aria-hidden="true" className="pointer-events-none absolute inset-y-0 right-0 left-40">
                <div
                  className="absolute inset-y-0 w-0.5 bg-foreground"
                  style={{ left: `${Math.min(100, (now / length) * 100)}%` }}
                />
              </div>
            )}
          </div>
        </div>
      </section>
    </Length>
  )
}

export function TimelineRow({ name, aside, children }: { name: string; aside?: ReactNode; children?: ReactNode }) {
  return (
    <li aria-label={name} className={cn(columns, 'border-t')}>
      <div className="sticky left-0 z-20 flex min-h-12 items-center justify-between gap-1 bg-card pr-2 pl-4">
        <b className="font-medium">{name}</b>
        {aside}
      </div>
      <div className="grid min-w-0 content-center gap-1 py-1.5">{children}</div>
    </li>
  )
}

const block =
  'absolute inset-y-0 flex min-w-3 items-center gap-1.5 rounded-md bg-primary px-2 text-left text-sm text-primary-foreground'
/** A fault that hits people instead of lasting: it has a start and no length. */
const point = 'rounded-l-none border border-l-4 border-foreground bg-background text-foreground'

type BlockProps = Span & { title: string }
const useBlockStyle = ({ from, to }: Span) => {
  const at = usePercent()
  const isPoint = to <= from
  return { isPoint, style: { left: at(from), width: isPoint ? 'auto' : at(to - from), maxWidth: `calc(100% - ${at(from)})` } }
}

export function FaultBlock({ title, from, to, isPlanned }: BlockProps & { isPlanned: boolean }) {
  const { isPoint, style } = useBlockStyle({ from, to })
  return (
    <div className="relative z-10 h-8">
      <span title={title} className={cn(block, isPoint && point, isPlanned && 'opacity-45')} style={style}>
        <span className="truncate">{title}</span>
      </span>
    </div>
  )
}

type FaultButtonProps = BlockProps & { hasClash: boolean } & Pick<ComponentProps<'button'>, 'onClick' | 'aria-pressed'>
export function FaultButton({ title, from, to, hasClash, ...props }: FaultButtonProps) {
  const { isPoint, style } = useBlockStyle({ from, to })
  return (
    <div className="relative z-10 h-8 pointer-coarse:h-11">
      <button
        type="button"
        title={title}
        className={cn(
          block,
          'cursor-pointer hover:underline hover:underline-offset-4 motion-reduce:transition-none transition-[left,width] duration-200 ease-[cubic-bezier(.23,1,.32,1)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-pressed:outline-2 aria-pressed:outline-offset-2 aria-pressed:outline-foreground',
          isPoint && point,
          hasClash && 'border-destructive bg-destructive text-primary-foreground',
        )}
        style={style}
        {...props}
      >
        {hasClash ? <TriangleAlertIcon role="img" aria-label="Çakışıyor" className="size-4 shrink-0" /> : null}
        <span className="truncate">{title}</span>
      </button>
    </div>
  )
}

/** A full line where the channel was sending, a dashed one where it stood still. */
export function Flow({ parts }: { parts: (Span & { isStopped: boolean })[] }) {
  const at = usePercent()
  if (parts.length === 0) return null
  return (
    <div aria-hidden="true" className="relative h-3">
      {parts.map(({ from, to, isStopped }) => (
        <span
          key={from}
          data-flow={isStopped ? 'stopped' : 'sending'}
          className={cn(
            'absolute',
            isStopped
              ? 'top-1/2 h-0 border-t-2 border-dashed border-foreground'
              : 'inset-y-0 rounded-xs bg-delivered',
          )}
          style={{ left: at(from), width: at(to - from) }}
        />
      ))}
    </div>
  )
}
