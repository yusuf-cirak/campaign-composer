import type { ReactNode, Ref } from 'react'
import { requestError } from '@/lib/messages'
import type { Part } from '@/lib/preparation'
import { cn } from '@/lib/utils'

type CardProps = {
  title: string
  icon: ReactNode
  action?: ReactNode
  /** The AI works on this card, or will after the current one. */
  state?: 'busy' | 'waiting'
  id?: string
  ref?: Ref<HTMLElement>
  children: ReactNode
}

export function Card({ title, icon, action, state, id, ref, children }: CardProps) {
  return (
    <section
      ref={ref}
      id={id}
      aria-label={title}
      aria-busy={state === 'busy'}
      tabIndex={-1}
      className={cn(
        'flex min-w-0 scroll-my-32 flex-col gap-3 rounded-2xl border border-transparent bg-card px-5 py-4 outline-none transition-[background-color,border-color] duration-300 focus-visible:border-foreground max-[22.5rem]:px-3 fit:min-h-0 fit:overflow-auto',
        state === 'busy' && 'border-input',
        state === 'waiting' && 'bg-card/50',
      )}
    >
      <div className="flex min-h-11 shrink-0 items-center gap-2.5 [&>span>svg]:size-5">
        <span aria-hidden="true">{icon}</span>
        <h2 className="text-xl font-semibold">{title}</h2>
        {action ? <div className="ml-auto">{action}</div> : null}
      </div>
      {children}
    </section>
  )
}

export const cardId = (part: Part) => `card-${part}`

/** Brings the card into view on a phone and marks it on a screen that shows all cards. */
export function goToCard(part: Part) {
  const card = document.getElementById(cardId(part))
  card?.focus({ preventScroll: true, focusVisible: true })
  card?.scrollIntoView({ block: 'nearest' })
}

/** Keeps the keyboard in the same card when the focused control is about to disappear. */
export const focusCard = (element: Element | null) =>
  element?.closest<HTMLElement>('section')?.focus({ preventScroll: true })

export const ActionError = ({ error, id }: { error: Error | null; id?: string }) =>
  error ? (
    <p id={id} role="alert" className="text-sm text-destructive">
      {requestError(error)}
    </p>
  ) : null
