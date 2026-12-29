import type { Fault, FaultKind, ScenarioMeta } from '@/api/scenario'
import { channelNames } from './messages'

export type { Fault, FaultKind }
export type Lane = 'ai' | 'sms' | 'email' | 'webhook' | 'worker' | 'api' | 'valkey' | 'postgres'
type FaultChannel = NonNullable<Fault['channel']>

export const lanes: { id: Lane; name: string }[] = [
  { id: 'ai', name: 'AI' },
  { id: 'sms', name: 'SMS' },
  { id: 'email', name: 'Email' },
  { id: 'webhook', name: 'Webhook' },
  { id: 'worker', name: 'Worker' },
  { id: 'api', name: 'api' },
  { id: 'valkey', name: 'Valkey' },
  { id: 'postgres', name: 'Postgres' },
]
/** Nothing is sent in a run of the AI, so these rows stay empty. */
export const isSendingLane = (lane: Lane) => lane === 'sms' || lane === 'email' || lane === 'webhook'

const laneOfDeath: Record<string, Lane> = {
  worker_death: 'worker',
  api_death: 'api',
  valkey_death: 'valkey',
  postgres_death: 'postgres',
}

/** A fault that names no channel is on both, so it has a block in both rows. */
export function lanesOf(kind: FaultKind, channel?: FaultChannel): Lane[] {
  if (kind.is_of_ai) return ['ai']
  const death = laneOfDeath[kind.kind]
  if (death) return [death]
  if (kind.kind.startsWith('webhook_')) return ['webhook']
  if (channel) return [channel]
  return kind.channels.length > 0 ? kind.channels : ['sms', 'email']
}

export const kindOf = (meta: ScenarioMeta, fault: Fault) => meta.faults.find((k) => k.kind === fault.kind)
export const kindsOfLane = (meta: ScenarioMeta, lane: Lane) =>
  meta.faults.filter((kind) => lanesOf(kind).includes(lane))

const DEFAULT_START = 10
const DEFAULT_LENGTH = 60

export function newFault(kind: FaultKind, lane: Lane, others: Fault[]): Fault {
  let n = 1
  while (others.some(({ id }) => id === `f${n}`)) n++
  const isWorker = kind.kind === 'worker_death'
  const channel = isWorker
    ? 'email'
    : kind.channels.find((c) => c === lane) ?? kind.channels[0]
  const seconds = kind.durations.includes(DEFAULT_LENGTH) ? DEFAULT_LENGTH : kind.durations[0]
  return {
    id: `f${n}`,
    kind: kind.kind,
    ...(channel && { channel }),
    at: kind.is_of_ai ? 0 : DEFAULT_START,
    ...(seconds && { seconds }),
    ...(isWorker && { count: 1, moment: 'accepted' }),
  }
}

/** A moment belongs to the work of one channel. Without one the time alone decides who dies. */
export function withMoment({ moment: _, channel, ...rest }: Fault, moment: string): Fault {
  return moment ? { ...rest, moment, channel: channel ?? 'email' } : rest
}

const answering = [
  'rate_limited',
  'unavailable',
  'server_error',
  'unauthorized',
  'unclear_refusal',
  'no_reply',
  'connection_lost',
  'too_late',
  'refused_people',
  'refused_campaign',
]
const disturbedWebhooks = ['webhook_late', 'webhook_duplicate', 'webhook_shuffled']

const closes = ({ kind, moment }: Fault) =>
  kind === 'refused_campaign' || kind === 'refused_text' || moment === 'cancelling'

/** Without a duration a fault stays until the end. */
const overlaps = (a: Fault, b: Fault) =>
  (!b.seconds || a.at < b.at + b.seconds) && (!a.seconds || b.at < a.at + a.seconds)

const hits = (fault: Fault, channel: FaultChannel) => !fault.channel || fault.channel === channel

function oneWayConflict(meta: ScenarioMeta, a: Fault, b: Fault): string | null {
  const [kindA, kindB] = [kindOf(meta, a), kindOf(meta, b)]
  if (!kindA || !kindB) return null
  const startsDuring = overlaps(a, { ...b, seconds: 1 })
  if (kindA.is_of_ai && kindB.is_of_ai) return 'ai_faults_twice'
  if (kindA.is_of_ai && (!kindB.is_death || b.moment)) return 'ai_with_sending'
  if (a.kind === 'ai_worker_death' && b.kind === 'worker_death') return 'workers_killed_twice'
  if (a.kind === 'worker_death' && b.kind === 'worker_death' && overlaps(a, b)) return 'workers_killed_twice'
  if (a.kind === 'postgres_death' && b.moment && startsDuring) return 'moment_needs_postgres'
  if (a.channel && b.channel && a.channel !== b.channel) return null
  if (a.kind === b.kind && overlaps(a, b)) return 'same_fault_twice'
  if (a.kind === 'unreachable' && answering.includes(b.kind) && overlaps(a, b)) return 'unreachable_with_answer'
  if (closes(a) && closes(b)) return 'channel_closed_twice'
  if (a.kind === 'webhook_lost' && disturbedWebhooks.includes(b.kind)) return 'webhook_lost_with_other'
  const needsAcceptance = b.moment === 'accepted' || b.moment === 'answered'
  if (kindA.is_blocking && !kindA.is_death && needsAcceptance && startsDuring) return 'moment_needs_acceptance'
  return null
}

/** The runner refuses the same pairs with the same reasons; a test compares the two. */
export const conflict = (meta: ScenarioMeta, a: Fault, b: Fault) =>
  oneWayConflict(meta, a, b) ?? oneWayConflict(meta, b, a)

const conflictTexts: Record<string, string> = {
  same_fault_twice: 'Aynı arıza aynı anda iki kez olamaz. Birini kaldır veya sürelerini ayır.',
  unreachable_with_answer: "Provider'a ulaşılamazken yanıt da gelemez. Sürelerini ayır.",
  channel_closed_twice: 'İkisi de bu kanalı kapatıyor. Birini kaldır.',
  webhook_lost_with_other: 'Webhook hiç gelmezken geç, çift veya sırasız da gelemez. Birini kaldır.',
  workers_killed_twice: "Worker'lar aynı anda ikinci kez öldürülemez. Birini kaldır veya sürelerini ayır.",
  moment_needs_acceptance:
    "Seçilen ölüm anı için provider'ın mesajı kabul etmesi gerekir, ama o sırada kabul etmiyor. Başlangıcı veya anı değiştir.",
  moment_needs_postgres: 'Postgres kapalıyken işi yapan worker bulunamaz. Worker ölümünü öne al veya anı kaldır.',
  ai_faults_twice: 'Bir koşuda tek AI arızası olabilir. Birini kaldır.',
  ai_with_sending: 'AI arızasında mesaj gönderilmez, bu yüzden gönderim arızasıyla denenemez. Birini kaldır.',
}

/** Why each fault cannot stand next to the others. */
export function clashes(meta: ScenarioMeta, faults: Fault[]): Map<string, string> {
  const found = new Map<string, string>()
  for (const [i, a] of faults.entries()) {
    for (const b of faults.slice(i + 1)) {
      const reason = conflict(meta, a, b)
      if (!reason) continue
      const text = conflictTexts[reason] ?? 'Bu iki arıza birlikte denenemez.'
      for (const [one, other] of [[a, b], [b, a]] as const)
        if (!found.has(one.id)) found.set(one.id, `"${titleOf(meta, other)}" ile çakışıyor. ${text}`)
    }
  }
  return found
}

/** What a run with these faults has to keep, as the runner lists it. */
export function promised(meta: ScenarioMeta, faults: Fault[]): { promise: string; fault?: string }[] {
  const isOfAI = faults.some((f) => kindOf(meta, f)?.is_of_ai)
  const list: { promise: string; fault?: string }[] = (isOfAI ? meta.ai_promises : meta.promises).map(
    (promise) => ({ promise }),
  )
  const isClosing = (channel: FaultChannel) => faults.some((f) => closes(f) && hits(f, channel))
  for (const fault of faults) {
    const kind = kindOf(meta, fault)
    if (!kind || (isOfAI && !kind.is_of_ai)) continue
    for (const promise of promisesOf(kind, fault)) {
      const goesOn = (['sms', 'email'] as const).some(
        (c) => (hits(fault, c) || promise === 'goes_on') && !isClosing(c),
      )
      if ((promise === 'resumes' || promise === 'goes_on') && !goesOn) continue
      if (promise === 'never_stops' && faults.length > 1) continue
      list.push({ promise, fault: fault.id })
    }
  }
  return list
}

function promisesOf(kind: FaultKind, { moment }: Fault): string[] {
  if (!moment) return kind.promises
  return [moment === 'cancelling' ? 'cancel_stops_rest' : 'half_batch_settled', 'goes_on']
}

export const momentNames: Record<string, string> = {
  chosen: 'kişiler seçilince',
  requested: 'istek yoldayken',
  accepted: 'provider kabul edince',
  answered: 'yanıt gelince',
  cancelling: 'iptal sürerken',
}

export const titleOf = (meta: ScenarioMeta, fault: Fault) => kindOf(meta, fault)?.title ?? 'Bilinmeyen arıza'

/** What stands on a block: "SMS: Webhook çift geliyor", "worker ölümü (2, provider kabul edince)". */
export function blockTitle(meta: ScenarioMeta, fault: Fault, lane: Lane): string {
  const title = titleOf(meta, fault)
  const details = [
    fault.count && fault.count > 1 ? String(fault.count) : null,
    fault.moment ? momentNames[fault.moment] : null,
  ].filter(Boolean)
  const channel = fault.channel && fault.channel !== lane ? `${channelNames[fault.channel]}: ` : ''
  return `${channel}${title}${details.length ? ` (${details.join(', ')})` : ''}`
}

const presetNames: Record<string, string> = {
  ai_error: 'AI hatası',
  ai_broken: 'AI bozuk yanıt',
  ai_silence: 'AI yanıt vermiyor',
  ai_worker_death: 'AI yazarken worker ölümü',
  lost_receipt: 'Yarım iş, kayıt da yok',
  death_in_outage: 'Kesintide ölen worker',
  missed_results: 'Sonuçları kaçıran api',
  all_down: 'Her şey kapandı',
  interrupted_cancel: 'Yarıda kalan iptal',
  unsteady_provider: 'Kararsız provider',
  bad_day: 'Kötü gün',
  hard_recipients: 'Zor alıcılar',
  closed_door: 'Kapalı kapı',
  silent_provider: 'Sessiz provider',
  refused_campaign: 'Reddedilen kampanya',
  refused_text: 'Reddedilen metin',
  approved_twice: 'Aynı onay iki kez geliyor',
  many_workers: 'Birden çok worker, biri ölüyor',
  consent_withdrawn: 'Onaydan sonra kapanan izin',
  retry_after: '429 ve Retry-After',
  errors_and_delay: 'Provider hatası ve gecikme',
  connection_lost: 'Kabul edip kopan bağlantı',
  case_together: 'Temel arızaların hepsi birden',
  valkey_death: 'Valkey ölümü',
  late_request: 'Geç kalan istek',
  all: 'Hepsi',
}
export const OWN_SCENARIO = 'Kendi senaryom'
export const presetName = (id: string) => (id ? presetNames[id] ?? id : OWN_SCENARIO)
