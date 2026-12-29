import type { Campaign } from '@/api/schema'
import { channelNames, formatNumber } from './messages'
import type { Channel } from './preparation'

export type Delivery = NonNullable<Channel['delivery']>
export type DeliveryStatus = keyof Delivery['counts']
type ReasonStatus = Delivery['reasons'][number]['status']

/** In the order of the bar and the list (D49). */
export const deliveryStatuses = [
  'delivered',
  'awaiting',
  'pending',
  'retry',
  'skipped',
  'failed',
  'unconfirmed',
] as const satisfies readonly DeliveryStatus[]

export const deliveryStatusNames: Record<DeliveryStatus, string> = {
  delivered: 'Teslim edildi',
  awaiting: 'Sonuç bekleniyor',
  pending: 'Gönderilecek',
  retry: 'Tekrar denenecek',
  skipped: 'Atlandı',
  failed: 'Başarısız',
  unconfirmed: 'Doğrulanamadı',
}

export const deliveryStatusHelp: Partial<Record<DeliveryStatus, string>> = {
  awaiting: 'Yola çıktı, ulaştığı henüz belli değil.',
  unconfirmed: 'Ulaşmış olabilir. Çift mesaj gitmesin diye yeniden gönderilmez.',
}

const reasonNames: Record<ReasonStatus, Record<string, string>> = {
  skipped: {
    consent_revoked: 'İzni kapandı',
    rule_mismatch: 'Kurala artık uymuyor',
    address_blocked: 'Adresi kapandı',
    cancelled: 'Gönderim iptal edildi',
  },
  failed: {
    landline: 'Sabit hat',
    invalid_format: 'Geçersiz numara',
    unknown_number: 'Numara bilinmiyor',
    mailbox_not_found: 'Var olmayan email adresi',
    mailbox_full: 'Posta kutusu dolu',
    unreachable: 'Telefona ulaşılamadı',
    content_rejected: 'Spam filtresi reddetti',
    recipient_rejected: 'Gönderim servisi bu kişiyi reddetti',
    unrecognized_error: 'Gönderim servisi tanınmayan bir hata verdi',
    unresolved_variable: 'Kişiye özel alan doldurulamadı',
    unknown_outcome: 'Gönderilip gönderilmediği anlaşılamadı',
    expired: 'Gönderim süresi doldu',
  },
  unconfirmed: { no_result: 'Sonuç hiç gelmedi' },
}

/** Why a message was skipped or failed, for a reason that stands alone. */
export const reasonText = (reason: string): string | undefined =>
  Object.values(reasonNames).find((names) => Object.hasOwn(names, reason))?.[reason]

export type ReasonLine = { text: string; count: number }

/** Reasons of one status. Codes this screen does not know are added up, so no person is lost. */
export function reasonLines({ reasons }: Delivery, status: DeliveryStatus): ReasonLine[] {
  const lines: ReasonLine[] = []
  let other = 0
  for (const { status: of, reason, count } of reasons) {
    if (of !== status || count === 0) continue
    const text = Object.hasOwn(reasonNames[of], reason) ? reasonNames[of][reason] : undefined
    if (text) lines.push({ text, count })
    else other += count
  }
  lines.sort((a, b) => b.count - a.count)
  if (other > 0) lines.push({ text: 'Diğer nedenler', count: other })
  return lines
}

/** People this channel has not tried yet or will try again. The cancel dialog counts them. */
export const remaining = ({ counts }: Delivery) => counts.pending + counts.retry

export const enabledChannels = ({ channels }: Campaign) => channels.filter((c) => c.enabled)
export const isCancelled = ({ delivery }: Channel) =>
  delivery?.status === 'cancelling' || delivery?.status === 'cancelled'

const RETRIES_LEFT = 'Ana gönderim bitti, hata alanlar tekrar denenecek'

/** Everybody was tried once. Only results and retries are left, which can take minutes. */
export const firstAttemptsDone = (campaign: Campaign) =>
  enabledChannels(campaign).every(({ delivery }) => delivery?.counts.pending === 0)

export function channelStatus({ delivery }: Channel): string {
  if (!delivery) return 'Hazırlanıyor'
  switch (delivery.status) {
    case 'cancelling':
      return 'İptal ediliyor'
    case 'cancelled':
      return 'İptal edildi'
    case 'completed':
      return delivery.counts.awaiting > 0 ? 'Sonuç bekleniyor' : 'Tamamlandı'
    case 'sending':
      if (delivery.wait) return delivery.wait.reason === 'auth' ? 'Gönderilemiyor' : 'Bekliyor'
      if (delivery.counts.pending > 0) return 'Gönderiliyor'
      return delivery.counts.retry > 0 ? RETRIES_LEFT : 'Sonuç bekleniyor'
  }
}

export function trackingTitle(campaign: Campaign): string {
  if (campaign.status === 'queued') return 'Alıcılar hazırlanıyor'
  if (campaign.status === 'completed') return 'Kampanya tamamlandı'
  if (!firstAttemptsDone(campaign)) return 'Gönderiliyor'
  return enabledChannels(campaign).some(({ delivery }) => delivery && delivery.counts.retry > 0)
    ? RETRIES_LEFT
    : 'Ana gönderim bitti, sonuç bekleniyor'
}

/** The only moments read aloud (D52). */
export function trackingMilestone(campaign: Campaign): string {
  if (campaign.status === 'completed') return 'Kampanya tamamlandı.'
  return campaign.channels
    .filter(isCancelled)
    .map((c) => `${channelNames[c.channel]} iptal edildi.`)
    .join(' ')
}

/** "3.000 SMS, 5.000 email, 6.200 farklı kişi" */
export function targetText(campaign: Campaign): string {
  const channels = enabledChannels(campaign)
  const parts = channels.map(
    (c) =>
      `${formatNumber(c.delivery?.target ?? c.recipients)} ${c.channel === 'sms' ? 'SMS' : 'email'}`,
  )
  if (channels.length > 1 && campaign.audience)
    parts.push(`${formatNumber(campaign.audience.unique_recipients)} farklı kişi`)
  return parts.join(', ')
}

/** A finished campaign whose results still arrive: "743 email için sonuç bekleniyor." */
export function awaitedText(campaign: Campaign): string | null {
  if (campaign.status !== 'completed') return null
  const awaited = enabledChannels(campaign)
    .filter((c) => (c.delivery?.counts.awaiting ?? 0) > 0)
    .map(
      (c) =>
        `${formatNumber(c.delivery?.counts.awaiting ?? 0)} ${c.channel === 'sms' ? 'SMS' : 'email'}`,
    )
  return awaited.length > 0
    ? `${awaited.join(' ve ')} için sonuç bekleniyor. Sayılar geldikçe güncellenir, en geç 72 saatte biter.`
    : null
}

/** "23 sa 41 dk", "2 dk 5 sn", "28 sn" */
export function formatDuration(ms: number): string {
  const seconds = Math.max(0, Math.ceil(ms / 1000))
  const minutes = Math.floor(seconds / 60)
  const hours = Math.floor(minutes / 60)
  if (hours > 0) return `${hours} sa ${minutes % 60} dk`
  if (minutes > 0) return `${minutes} dk ${seconds % 60} sn`
  return `${seconds} sn`
}
