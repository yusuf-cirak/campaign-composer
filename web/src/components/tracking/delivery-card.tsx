import { MailIcon, MessageSquareIcon } from 'lucide-react'
import type { Campaign } from '@/api/schema'
import { Card } from '@/components/campaign/card'
import { Notice } from '@/components/campaign/notice'
import { Button } from '@/components/ui/button'
import {
  channelStatus,
  type Delivery,
  deliveryStatuses,
  deliveryStatusHelp,
  deliveryStatusNames,
  formatDuration,
  isCancelled,
  reasonLines,
} from '@/lib/delivery'
import { channelNames, formatNumber } from '@/lib/messages'
import type { Channel, ChannelName } from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { useTimeLeft } from '@/live/server-clock'
import { StatusKey, StatusMark } from './status-mark'
import { useCancelChannel } from './use-cancel-channel'

export const channelIcons = { sms: MessageSquareIcon, email: MailIcon }

export function DeliveryCard({ campaign, channel }: { campaign: Campaign; channel: Channel }) {
  const { channel: name, delivery } = channel
  const { ask, card, dialog, message, disabled } = useCancelChannel(campaign, channel)
  const Icon = channelIcons[name]
  return (
    <Card
      ref={card}
      title={channelNames[name]}
      icon={<Icon />}
      action={
        delivery?.status === 'sending' ? (
          <Button
            variant="outline"
            aria-label={`İptal et: ${channelNames[name]}`}
            disabled={disabled}
            onClick={ask}
          >
            İptal et
          </Button>
        ) : null
      }
    >
      <p className="-mt-2 text-sm text-muted-foreground">{channelStatus(channel)}</p>
      {message ? (
        <p
          role={message.failed ? 'alert' : 'status'}
          className={cn('text-sm font-medium', message.failed && 'text-destructive')}
        >
          {message.text}
        </p>
      ) : null}
      {delivery && isCancelled(channel) ? <CancelledBand name={name} delivery={delivery} /> : null}
      {delivery?.wait && delivery.status === 'sending' ? (
        <WaitNotice name={name} wait={delivery.wait} />
      ) : null}
      <StatusBar name={name} delivery={delivery} />
      {delivery ? (
        <StatusList delivery={delivery} />
      ) : (
        <p className="text-muted-foreground">
          Gönderilecek kişiler yazılıyor, sayılar birkaç saniye içinde gelir. Gönderim başlayınca
          iptal edebilirsin.
        </p>
      )}
      {dialog}
    </Card>
  )
}

function StatusBar({ name, delivery }: { name: ChannelName; delivery: Delivery | null }) {
  const label = delivery
    ? `${formatNumber(delivery.target)} kişiden ${formatNumber(delivery.counts.delivered)} kişiye teslim edildi`
    : 'alıcılar hazırlanıyor'
  return (
    <div
      role="img"
      aria-label={`${channelNames[name]}: ${label}`}
      className="flex h-8 shrink-0 overflow-hidden rounded-sm border border-foreground bg-background"
    >
      {delivery && delivery.target > 0
        ? deliveryStatuses.map((status) => (
            <span
              key={status}
              data-status-fill={status}
              className="shrink-0 shadow-[inset_-1px_0_var(--background)] transition-[width] duration-300 ease-[cubic-bezier(.23,1,.32,1)] motion-reduce:transition-none"
              style={{ width: `${(delivery.counts[status] / delivery.target) * 100}%` }}
            />
          ))
        : null}
    </div>
  )
}

function StatusList({ delivery }: { delivery: Delivery }) {
  return (
    <ul>
      {deliveryStatuses.map((status) => {
        const count = delivery.counts[status]
        const reasons = count > 0 ? reasonLines(delivery, status) : []
        const help = count > 0 ? deliveryStatusHelp[status] : undefined
        return (
          <li
            key={status}
            className={cn(
              'grid grid-cols-[1.25rem_1.375rem_minmax(0,1fr)_auto] items-center gap-x-2.5 border-t max-sm:gap-x-1.5 py-1.5',
              count === 0 && 'text-muted-foreground',
            )}
          >
            <StatusMark status={status} />
            <StatusKey status={status} />
            <span>{deliveryStatusNames[status]}</span>
            <b
              data-count={status}
              className={count === 0 ? 'text-lg font-normal' : 'text-lg font-semibold'}
            >
              {formatNumber(count)}
            </b>
            {help ? (
              <p className="col-span-2 col-start-3 text-sm text-muted-foreground">{help}</p>
            ) : null}
            {status === 'retry' && count > 0 && delivery.next_retry_at ? (
              <NextRetry at={delivery.next_retry_at} />
            ) : null}
            {reasons.length > 0 ? (
              <ul className="col-span-2 col-start-3 text-sm text-muted-foreground">
                {reasons.map((reason) => (
                  <li key={reason.text} className="flex justify-between gap-3">
                    <span>{reason.text}</span>
                    <span>{formatNumber(reason.count)}</span>
                  </li>
                ))}
              </ul>
            ) : null}
          </li>
        )
      })}
    </ul>
  )
}

function NextRetry({ at }: { at: string }) {
  const left = useTimeLeft(at)
  return (
    <p className="col-span-2 col-start-3 text-sm text-muted-foreground">
      Mesaj ulaşamadı, aralıklarla yeniden denenir. Sıradaki deneme{' '}
      {left > 0 ? `${formatDuration(left)} sonra` : 'birazdan'}.
    </p>
  )
}

type Wait = NonNullable<Delivery['wait']>

function WaitNotice({ name, wait }: { name: ChannelName; wait: Wait }) {
  const left = useTimeLeft(wait.until)
  const channel = channelNames[name]
  const when = left > 0 ? `${formatDuration(left)} sonra` : 'Birazdan'
  if (wait.reason === 'auth')
    return (
      <Notice tone="error" title="Gönderim servisi erişim anahtarını reddetti">
        <p className="text-sm">
          Anahtarı sistem yöneticisi düzeltmeli. {when} yeniden denenir. Kimse atlanmaz, düzelince{' '}
          {channel} kaldığı yerden sürer.
        </p>
      </Notice>
    )
  return (
    <Notice
      tone="warning"
      title={
        wait.reason === 'rate_limited'
          ? 'Gönderim servisi yavaşlamamızı istedi'
          : 'Gönderim servisi yanıt vermiyor'
      }
    >
      <p className="text-sm">
        {when} {channel} kendiliğinden {wait.reason === 'rate_limited' ? 'sürer' : 'yeniden denenir'}
        . Kimse atlanmaz.
      </p>
    </Notice>
  )
}

const cancelReasons: Record<string, (channel: string) => string> = {
  user: (channel) => `${channel} gönderimini iptal ettin.`,
  content_rejected: (channel) => `${channel} iptal edildi: spam filtresi metni herkeste reddetti.`,
  request_rejected: (channel) =>
    `${channel} iptal edildi: gönderim servisi bu metinle gönderimi reddetti.`,
}

/** Cancelling is the channel's state, not a person's, so it is a dark band and never a count (D49). */
function CancelledBand({ name, delivery }: { name: ChannelName; delivery: Delivery }) {
  const reason = delivery.cancel_reason ?? ''
  const channel = channelNames[name]
  const why = Object.hasOwn(cancelReasons, reason) ? cancelReasons[reason]?.(channel) : undefined
  return (
    <div className="grid gap-2 rounded-lg bg-primary p-3.5 text-primary-foreground">
      <p className="font-semibold">{why ?? `${channel} gönderimi iptal edildi.`}</p>
      <p className="text-sm">
        {delivery.status === 'cancelling'
          ? 'Kalan kişiler listeden çıkarılıyor, yeni mesaj gitmiyor.'
          : 'Kalan kişilere mesaj gitmeyecek.'}
        {delivery.counts.awaiting > 0 ? ' Yola çıkanların sonucu gelmeye devam ediyor.' : null}
      </p>
    </div>
  )
}
