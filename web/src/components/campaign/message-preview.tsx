import { type ReactNode, useLayoutEffect, useRef } from 'react'
import { cn } from '@/lib/utils'

const SAMPLE_NAMES: Record<string, string> = { first_name: 'Elif', last_name: 'Yılmaz' }

/** Shows variables with sample values. Everything stays text; nothing is parsed as HTML. */
function withSampleNames(text: string): ReactNode[] {
  return text.split(/(\{\{(?:first|last)_name\}\})/).map((part, index) => {
    const sample = SAMPLE_NAMES[part.slice(2, -2)]
    return part.startsWith('{{') && sample ? (
      <span key={index} className="border-b-[1.5px] border-dashed border-muted-foreground">
        {sample}
      </span>
    ) : (
      part
    )
  })
}

const Caret = () => (
  <span
    data-caret
    aria-hidden="true"
    className="ml-0.5 inline-block h-[1.05em] w-0.5 animate-caret-blink bg-foreground align-[-.15em]"
  />
)

/** Each word fades in once. Text only grows at its end, so the position is a stable key. */
const Arriving = ({ text }: { text: string }) =>
  text.match(/\S+\s*|\s+/g)?.map((word, index) => (
    <span key={index} className="animate-in duration-200 fade-in-30">
      {withSampleNames(word)}
    </span>
  ))

type SmsProps = {
  text: string
  optOut?: string
  writing?: boolean
  /** The AI is about to replace this text. */
  outdated?: boolean
}

export function SmsPreview({ text, optOut, writing = false, outdated = false }: SmsProps) {
  return (
    <div
      className={cn(
        'rounded-xl border bg-background transition-opacity duration-200 px-4 py-3.5 whitespace-pre-line wrap-anywhere',
        outdated && 'opacity-50',
      )}
    >
      {writing ? <Arriving text={text} /> : text}
      {writing ? <Caret /> : null}
      {optOut ? <span className="text-muted-foreground">{optOut}</span> : null}
    </div>
  )
}

export type EmailText = {
  subject: string
  heading: string
  paragraphs: string[]
  button_text: string
  /** Known once the text is final. The marketer checks where the button leads before launching. */
  button_url?: string
}

type EmailProps = { email: EmailText; optOut?: string; outdated?: boolean }

/** Without `optOut` the text is still being written. */
export function EmailPreview({ email, optOut, outdated = false }: EmailProps) {
  const writing = optOut === undefined
  const box = useRef<HTMLDivElement>(null)
  const atEnd = useRef(true)

  // The box scrolls by itself on large screens: stay at the end unless the reader moved away.
  useLayoutEffect(() => {
    if (writing && atEnd.current && box.current) box.current.scrollTop = box.current.scrollHeight
  })

  const { subject, heading, paragraphs, button_text, button_url } = email
  const last = button_text ? 'button' : paragraphs.length ? 'text' : heading ? 'heading' : 'subject'
  return (
    <div
      ref={box}
      onScroll={({ currentTarget: el }) => {
        atEnd.current = el.scrollTop + el.clientHeight >= el.scrollHeight - 8
      }}
      tabIndex={writing ? undefined : 0}
      role="group"
      aria-label="Email önizlemesi"
      className={cn(
        'min-h-0 overflow-auto rounded-xl border bg-background wrap-anywhere transition-opacity duration-200',
        outdated && 'opacity-50',
      )}
    >
      <div className="sticky top-0 grid gap-0.5 border-b bg-background px-4 py-2">
        <span className="text-sm text-muted-foreground">Konu</span>
        <strong className="font-semibold">
          {writing ? <Arriving text={subject} /> : subject}
          {writing && last === 'subject' ? <Caret /> : null}
        </strong>
      </div>
      <div className="grid justify-items-start gap-2.5 px-4 py-3">
        {heading ? (
          <h3 className="text-xl leading-tight font-semibold text-balance">
            {writing ? <Arriving text={heading} /> : heading}
            {writing && last === 'heading' ? <Caret /> : null}
          </h3>
        ) : null}
        {paragraphs.map((paragraph, index) => (
          <p key={index} className="whitespace-pre-line">
            {writing ? <Arriving text={paragraph} /> : withSampleNames(paragraph)}
            {writing && last === 'text' && index === paragraphs.length - 1 ? <Caret /> : null}
          </p>
        ))}
        {button_text ? (
          <span className="rounded-md bg-primary px-4 py-2 font-medium text-primary-foreground">
            {writing ? <Arriving text={button_text} /> : button_text}
          </span>
        ) : null}
        {button_url ? (
          <p className="text-sm text-muted-foreground">Düğme şu adresi açar: {button_url}</p>
        ) : null}
      </div>
      {writing ? null : (
        <p className="border-t px-4 py-2 text-sm text-muted-foreground">{optOut}</p>
      )}
    </div>
  )
}
