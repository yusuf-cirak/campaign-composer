import { formatNumber } from '@/lib/messages'
import { cn } from '@/lib/utils'

/** Counted as the server does: letters, not UTF-16 units, so an emoji is not two. */
const lengthOf = (text: string) => [...text.trim()].length

export const textFits = (text: string, limit: number) => {
  const length = lengthOf(text)
  return length > 0 && length <= limit
}

type Props = { id: string; text: string; limit: number; className?: string }

export function TextMeter({ id, text, limit, className }: Props) {
  const length = lengthOf(text)
  const over = length - limit
  return (
    <p
      id={id}
      className={cn(
        'text-sm text-muted-foreground',
        over > 0 && 'font-medium text-destructive',
        className,
      )}
    >
      {formatNumber(length)}/{formatNumber(limit)} karakter
      {over > 0 ? `. ${formatNumber(over)} karakter kısalt.` : null}
    </p>
  )
}
