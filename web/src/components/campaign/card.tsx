import type { ReactNode, Ref } from 'react'
import { requestError } from '@/lib/messages'

type CardProps = {
  title: string
  icon: ReactNode
  action?: ReactNode
  busy?: boolean
  ref?: Ref<HTMLElement>
  children: ReactNode
}

export function Card({ title, icon, action, busy, ref, children }: CardProps) {
  return (
    <section
      ref={ref}
      aria-label={title}
      aria-busy={busy}
      tabIndex={-1}
      className="flex min-w-0 flex-col gap-3 rounded-2xl bg-card px-5 py-4 max-[22.5rem]:px-3 outline-none fit:min-h-0 fit:overflow-auto"
    >
      <div className="flex min-h-8 shrink-0 items-center gap-2.5 [&>span>svg]:size-5">
        <span aria-hidden="true">{icon}</span>
        <h2 className="text-xl font-semibold">{title}</h2>
        {action ? <div className="ml-auto">{action}</div> : null}
      </div>
      {children}
    </section>
  )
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
