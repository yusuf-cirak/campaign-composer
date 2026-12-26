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
  reasonLines,
  remaining,
} from '@/lib/delivery'
import { channelNames, formatNumber } from '@/lib/messages'
import type { Channel, ChannelName } from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { useTimeLeft } from '@/live/server-clock'
import { StatusKey, StatusMark } from './status-mark'
import { type Control, useChannelControl } from './use-channel-control'

export const channelIcons = { sms: MessageSquareIcon, email: MailIcon }

export function DeliveryCard({ campaign, channel }: { campaign: Campaign; channel: Channel }) {
  const { channel: name, delivery } = channel
  const { ask, card, dialog, message, disabled } = useChannelControl(campaign, channel)
  const Icon = channelIcons[name]
  return (
    <Card
      ref={card}
      title={channelNames[name]}
      icon={<Icon />}
      action={
        delivery?.status === 'sending' ? (
          <Button variant="outline" disabled={disabled} onClick={() => ask('pause')}>
            {channelNames[name]}'i durdur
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
      {delivery?.pause && delivery.status === 'paused' ? (
        <Decision
          name={name}
          delivery={delivery}
          pause={delivery.pause}
          disabled={disabled}
          onAsk={ask}
        />
      ) : null}
      {delivery?.wait && delivery.status === 'sending' ? (
        <WaitNotice name={name} wait={delivery.wait} />
      ) : null}
      <StatusBar name={name} delivery={delivery} />
      {delivery ? (
        <StatusList delivery={delivery} />
      ) : (
        <p className="text-muted-foreground">
          Gönderilecek kişiler yazılıyor, sayılar birkaç saniye içinde gelir. Gönderim başlayınca
          durdurabilirsin.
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

type Pause = NonNullable<Delivery['pause']>

function pauseText(name: ChannelName, { by, reason, affected }: Pause) {
  const channel = channelNames[name]
  if (by === 'user')
    return { why: `${channel}'i durdurdun.`, after: 'Devam edersen kaldığı yerden sürer.' }
  const after = 'Devam edersen aynı metin gider ve bu neden kanalı yeniden durdurmaz.'
  if (reason === 'content_rejected')
    return {
      why: `${channel} durduruldu: spam filtresi metni reddetti, ${formatNumber(affected)} kişiye ulaşmadı.`,
      after,
    }
  if (reason === 'request_rejected')
    return { why: `${channel} durduruldu: gönderim servisi bu metinle gönderimi reddetti.`, after }
  return { why: `${channel} durduruldu: gönderim servisi bir sorun bildirdi.`, after }
}

type DecisionProps = {
  name: ChannelName
  delivery: Delivery
  pause: Pause
  disabled: boolean
  onAsk: (control: Control) => void
}

/** The stop is the channel's state, not a person's, so it is a dark band and never a count (D49). */
function Decision({ name, delivery, pause, disabled, onAsk }: DecisionProps) {
  const left = useTimeLeft(pause.decide_by)
  const { why, after } = pauseText(name, pause)
  return (
    <div className="grid gap-2 rounded-lg bg-primary p-3.5 text-primary-foreground [--ring:var(--primary-foreground)]">
      <p>
        <strong className="font-semibold">{why}</strong> {formatNumber(remaining(delivery))} kişi
        bekliyor.
      </p>
      <p className="text-sm">
        {left > 0
          ? `${formatDuration(left)} içinde karar vermezsen gönderim biter. ${after}`
          : 'Karar süresi doldu, gönderim bitiriliyor.'}
      </p>
      {left > 0 ? (
        <div className="flex flex-wrap gap-2.5">
          <Button
            variant="outline"
            className="text-foreground max-sm:flex-1"
            disabled={disabled}
            onClick={() => onAsk('resume')}
          >
            Devam et
          </Button>
          <Button
            variant="ghost"
            className="border-current hover:not-disabled:bg-primary-foreground/15 max-sm:flex-1"
            disabled={disabled}
            onClick={() => onAsk('finish')}
          >
            Bitir
          </Button>
        </div>
      ) : null}
    </div>
  )
}
