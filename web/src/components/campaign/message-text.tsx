import { type Channel, smsSize, subjectSize } from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { EmailPreview, SmsPreview } from './message-preview'

/**
 * A function, not a component: where the text was just written, React keeps the same preview and the
 * email box does not jump back to its top.
 */
export function finalText(channel: Channel, outdated = false) {
  if (!channel.content) return null
  const { opt_out_text: optOut } = channel.content
  return channel.channel === 'sms' ? (
    <SmsPreview text={channel.content.text} optOut={optOut} outdated={outdated} />
  ) : (
    <EmailPreview email={channel.content} optOut={optOut} outdated={outdated} />
  )
}

export const FinalText = ({ channel }: { channel: Channel }) => finalText(channel)

const over = (size: { characters: number; limit: number }) =>
  cn(size.characters > size.limit && 'font-medium text-destructive')

type SmsMeterProps = { text: string; optOut: string; id?: string }

export function SmsMeter({ text, optOut, id }: SmsMeterProps) {
  const size = smsSize(text, optOut)
  return (
    <p id={id} className="flex flex-wrap gap-x-3.5 text-sm text-muted-foreground">
      <span className={over(size)}>
        {size.characters}/{size.limit} karakter, ret metni dahil
      </span>
      <span>{size.parts} SMS olarak ücretlendirilir</span>
    </p>
  )
}

export function SubjectMeter({ subject, id }: { subject: string; id?: string }) {
  const size = subjectSize(subject)
  return (
    <p id={id} className="flex flex-wrap gap-x-3.5 text-sm text-muted-foreground">
      <span className={over(size)}>
        Konu {size.characters}/{size.limit} karakter
      </span>
      <span>Örnek ad: Elif</span>
    </p>
  )
}
