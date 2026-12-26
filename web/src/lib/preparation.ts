import type { Campaign } from '@/api/schema'
import { channelNames, formatNumber, needsAcknowledgement } from './messages'

export type Channel = Campaign['channels'][number]
export type ChannelName = Channel['channel']
export type Part = 'audience' | ChannelName
type Generation = NonNullable<Campaign['generation']>

const SMS_LIMIT = 160
const SUBJECT_LIMIT = 80

export const isRunning = ({ generation }: Campaign) =>
  generation?.status === 'running' || generation?.status === 'queued'

const generationNames: Record<Generation['kind'], string> = {
  rule: 'İstek okunuyor',
  content: 'Metinler yazılıyor',
  audience_revision: 'Kitle değiştiriliyor',
  sms_revision: 'SMS yazılıyor',
  email_revision: 'Email yazılıyor',
}

/** What the AI is doing now, or null. Everything that changes the campaign waits for it (D48). */
export const busyWith = (campaign: Campaign) =>
  campaign.generation && isRunning(campaign) ? generationNames[campaign.generation.kind] : null

export const failedGeneration = ({ generation }: Campaign, kind: Generation['kind']) =>
  generation?.status === 'failed' && generation.kind === kind ? generation : null

/** Selected channels that have recipients but no text yet. */
export const missingTexts = ({ channels }: Campaign) =>
  channels.filter((c) => c.enabled && c.recipients > 0 && !c.content)

export const findChannel = ({ channels }: Campaign, name: ChannelName) =>
  channels.find((c) => c.channel === name)

/** The editable fields of a message as plain text. Paragraphs are separated by an empty line. */
export type MessageText = Record<string, string>

export function textOf(channel: Channel | undefined): MessageText | null {
  if (!channel?.content) return null
  if (channel.channel === 'sms') return { text: channel.content.text }
  const { subject, heading, paragraphs, button_text } = channel.content
  return { subject, heading, body: paragraphs.join('\n\n'), button_text }
}

export const splitParagraphs = (body: string) =>
  body
    .split(/\n\s*\n/)
    .map((paragraph) => paragraph.trim())
    .filter(Boolean)

export function toContent({ body, ...fields }: MessageText): object {
  return body === undefined ? fields : { ...fields, paragraphs: splitParagraphs(body) }
}

export const sameText = (a: MessageText | null, b: MessageText | null) =>
  JSON.stringify(a && toContent(a)) === JSON.stringify(b && toContent(b))

const length = (text: string) => [...text].length

// Letters of the GSM 03.38 alphabet. Any other letter switches the whole SMS to 70-letter parts.
const GSM =
  /^[\n\r @£$¥èéùìòÇØøÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ!"#¤%&'()*+,\-./0-9:;<=>?¡A-ZÄÖÑÜ§¿a-zäöñüà^{}\\[~\]|€]*$/
const GSM_DOUBLE = /[\^{}\\[~\]|€]/g

export function smsSize(text: string, optOut: string) {
  const full = text + optOut
  const gsm = GSM.test(full)
  const units = full.length + (gsm ? (full.match(GSM_DOUBLE)?.length ?? 0) : 0)
  const [single, joined] = gsm ? [160, 153] : [70, 67]
  return {
    characters: length(full),
    limit: SMS_LIMIT,
    parts: units <= single ? 1 : Math.ceil(units / joined),
  }
}

export const subjectSize = (subject: string) => ({
  characters: length(subject),
  limit: SUBJECT_LIMIT,
})

const shorten = (what: string, { characters, limit }: { characters: number; limit: number }) =>
  `${what} ${characters} karakter. ${characters - limit} karakter kısalt.`

type Issue = NonNullable<Channel['content']>['issues'][number]

function issueText(channel: Channel, { field, code }: Issue): string {
  const name = channelNames[channel.channel]
  if (code === 'too_long' && channel.channel === 'sms' && channel.content)
    return shorten('SMS', smsSize(channel.content.text, channel.content.opt_out_text))
  if (code === 'too_long' && channel.channel === 'email' && channel.content && field === 'subject')
    return shorten('Email konusu', subjectSize(channel.content.subject))
  if (code === 'empty') return `${name} metninde boş alan var.`
  if (code === 'unknown_variable') return `${name} metninde kullanılamayan bir değişken var.`
  if (code === 'link_not_allowed') return `${name} metninde izin verilmeyen bir bağlantı var.`
  if (code === 'discount_changed') return `${name} metnindeki indirim, istediğin indirimden farklı.`
  return `${name} metni kurallara uymuyor.`
}

export const issueTexts = (channel: Channel, severity: Issue['severity']) =>
  (channel.content?.issues ?? [])
    .filter((issue) => issue.severity === severity)
    .map((issue) => issueText(channel, issue))

/** Why the marketer cannot leave the audience step yet. */
export function audienceBlockers(campaign: Campaign): string[] {
  if (!campaign.audience) return ['İstek okunuyor.']
  if (needsAcknowledgement(campaign)) return ['Uygulanamayan koşulu onayla veya kitleyi değiştir.']
  if (campaign.generation?.kind === 'audience_revision' && isRunning(campaign))
    return ['Kitle değiştiriliyor.']
  const enabled = campaign.channels.filter((c) => c.enabled)
  if (enabled.length > 0 && enabled.every((c) => c.recipients === 0))
    return ['Bu kitlede kimse yok. Kitleyi değiştir.']
  return []
}

/** Why the campaign cannot be launched yet, most important first. The server checks all again. */
export function launchBlockers(campaign: Campaign, editing: readonly ChannelName[]): string[] {
  const reasons = audienceBlockers(campaign)
  const busy = busyWith(campaign)
  if (busy && reasons.length === 0) reasons.push(`${busy}, bitmesini bekle.`)
  const enabled = campaign.channels.filter((c) => c.enabled)
  if (campaign.audience && enabled.length === 0) reasons.push('En az bir kanal aç.')
  for (const channel of enabled) {
    const name = channelNames[channel.channel]
    if (channel.recipients === 0) reasons.push(`${name} alacak kimse yok. Kanalı kapat.`)
    else if (editing.includes(channel.channel))
      reasons.push(`${name} değişikliğini kaydet veya vazgeç.`)
    else if (!channel.content) {
      if (!busy && !needsAcknowledgement(campaign)) reasons.push(`${name} metni eksik.`)
    } else reasons.push(...issueTexts(channel, 'error'))
  }
  return reasons
}

/** What the marketer should know before confirming. None of these stops the launch. */
export function launchWarnings(campaign: Campaign): string[] {
  const { audience } = campaign
  if (!audience) return []
  const enabled = campaign.channels.filter((c) => c.enabled)
  const warnings: string[] = []
  if (audience.everyone) warnings.push('Bu kampanya, izin veren bütün müşterilere gidiyor.')
  if (audience.unsupported.length > 0)
    warnings.push(
      `Uygulanamayan koşul: ${audience.unsupported.join(', ')}. Bu koşul olmadan gönderiyorsun.`,
    )
  if (audience.include_blocked) {
    const blocked = enabled.filter((c) => blockedTotal(c) > 0).map(blockedText)
    if (blocked.length > 0) warnings.push(`${blocked.join(' ve ')} de denenecek.`)
  }
  return [...warnings, ...enabled.flatMap((c) => issueTexts(c, 'warning'))]
}

export const blockedTotal = ({ blocked }: Channel) => blocked.reduce((sum, b) => sum + b.count, 0)

export const blockedText = (channel: Channel) =>
  `${formatNumber(blockedTotal(channel))} kapalı ${channel.channel === 'sms' ? 'telefon' : 'email adresi'}`

/** "3.000 SMS ve 5.000 email" */
export const messageCounts = ({ channels }: Campaign) =>
  channels
    .filter((c) => c.enabled)
    .map((c) => `${formatNumber(c.recipients)} ${c.channel === 'sms' ? 'SMS' : 'email'}`)
    .join(' ve ')
