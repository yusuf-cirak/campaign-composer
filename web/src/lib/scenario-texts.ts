import { ApiError } from '@/api/client'
import type { Result, Run, RunEvent, RunSummary, Verdict } from '@/api/scenario'
import { answerLost, channelNames, formatNumber } from './messages'

/** "2 dk 30 sn", "5 dk", "28 sn" */
export function formatSpan(ms: number): string {
  const seconds = Math.max(0, Math.round(ms / 1000))
  const parts = [seconds >= 60 && `${Math.floor(seconds / 60)} dk`, (seconds % 60 || !seconds) && `${seconds % 60} sn`]
  return parts.filter(Boolean).join(' ')
}

export const resultNames: Record<Result, string> = {
  kept: 'Tutuldu',
  known_limit: 'Bilinen sınır',
  untested: 'Denenmedi',
  broken: 'Bozuldu',
}
/** The worst one first. */
export const results = ['broken', 'untested', 'known_limit', 'kept'] as const satisfies readonly Result[]

type PromiseText = { text: string; unit?: string }
const people = 'kişi'
const promises: Record<string, PromiseText> = {
  nobody_lost: { text: 'Kimse kaybolmaz', unit: people },
  no_second_message: { text: 'Kimseye aynı mesaj gereksiz yere iki kez gitmez', unit: people },
  numbers_match: { text: 'Ekrandaki sayılar gerçek kayıtlarla aynıdır', unit: 'sayı' },
  consent_respected: { text: 'İzni kapalı olana mesaj gitmez', unit: people },
  within_speed: { text: 'Bir kanaldan saniyede en fazla 100 mesaj gider', unit: 'kanal' },
  launched_once: { text: 'Onay kaç kez gelirse gelsin kampanya bir kez başlar', unit: 'onay' },
  completes_itself: { text: 'Kampanya kendiliğinden tamamlanır' },
  nobody_failed: { text: 'Kimse bu arıza yüzünden başarısız olmaz', unit: people },
  waits_as_asked: { text: "Kanal, provider'ın istediği süre kadar bekler", unit: 'bekleme' },
  resumes: { text: 'Arıza bitince gönderim en geç 1 dk 40 sn içinde sürer' },
  waits_openly: { text: 'Kanal iptal edilmez, neden beklediği ekranda yazar' },
  found_by_asking: { text: "Yanıtsız kalan mesaj provider'a sorularak bulunur, yeniden gönderilmez", unit: 'istek' },
  results_found: { text: "Gelmeyen sonuçlar provider'a sorularak bulunur", unit: 'istek' },
  at_most_three: { text: 'Aynı mesaj bir kişiye aynı kanaldan en fazla 3 kez gider', unit: people },
  only_they_fail: { text: 'Yalnızca reddedilen kişiler başarısız olur', unit: people },
  only_this_channel_stops: { text: 'Yalnızca bu kanal iptal olur, diğeri sürer', unit: 'kanal' },
  spaced_retries: { text: 'En fazla 3 kez aralıklarla tekrar denenir, diğer kişiler beklemez', unit: people },
  not_repeated: { text: 'Tekrar denenmez, adres kapatılır', unit: people },
  consent_closes: { text: 'Kişinin izni kapanır, yeni mesaj gitmez', unit: people },
  waits_a_minute: { text: 'Hata bütün grupta görülünce kanal bir dakika bekler' },
  counted_once: { text: 'Her sonuç bir kez sayılır', unit: people },
  closing_stops_message: { text: 'Son kontrolden önce kapanan izin mesajı durdurur', unit: people },
  goes_on: { text: 'Gönderim en geç 2 dk 30 sn içinde sürer' },
  half_batch_settled: { text: 'Yarım kalan iş kaybolmaz ve yinelenmez', unit: people },
  never_stops: { text: 'Gönderim hiç durmaz' },
  missed_results_found: { text: 'Kapalıyken kaçan sonuçlar sorularak bulunur', unit: 'istek' },
  cancel_stops_rest: { text: 'İptalden sonra yeni mesaj gitmez, bekleyenler atlanır', unit: people },
  campaign_ready: { text: 'Kampanya hazır hale gelir' },
  no_needless_paid_call: { text: 'Gereksiz ücretli AI çağrısı yapılmaz', unit: 'çağrı' },
  error_shown: { text: 'Hata en geç 1 dk 45 sn içinde ekranda görünür' },
  not_repeated_by_itself: { text: 'Yanıtsız kalan çağrı kendiliğinden tekrarlanmaz' },
  retry_completes: { text: '"Tekrar dene" ile kampanya tamamlanır' },
  corrected_once: { text: 'Bozuk yanıt tek düzeltme çağrısıyla düzelir' },
  writing_restarts: { text: 'Metin en geç 3 dakikada yeniden yazılmaya başlar' },
}
export const promiseText = (promise: string) => promises[promise]?.text ?? promise

const untestedReasons: Record<string, string> = {
  no_evidence: 'Kanıt toplanamadı.',
  consents_not_read: 'İzinler 2 dakikadan uzun süre okunamadı.',
  no_effect: 'Arıza kimseye denk gelmedi.',
  nobody_waiting: 'Arıza bittiğinde gönderilecek kimse kalmamıştı.',
  not_first_batch: 'Hata ilk gruba denk gelmedi; önceki teslimler metnin sağlam olduğunu göstermişti.',
  moment_missed: 'Seçilen an bir dakikada yakalanamadı, kimse öldürülmedi.',
  moment_unknown: 'Koşu yöneticisi o sırada kapandı; seçilen anın yakalanıp yakalanmadığı bilinmiyor.',
  not_enough_running: 'Öldürülecek kadar çalışan worker yoktu.',
}
const endReasons: Record<string, string> = {
  docker_unavailable: "Docker'a erişim olmadığı için servis öldürülemedi.",
  provider_restarted: 'Provider koşu sırasında yeniden başladı, kanıtı kayboldu.',
  owner_unknown: 'Koşuyu başlatan tarayıcı bulunamadı.',
  campaign_failed: 'Kampanya hazırlanamadı.',
  campaign_not_ready: 'Kampanya zamanında hazır olmadı.',
  time_limit: 'Son arızadan sonra 8 dakika doldu, gönderim bitmedi.',
  failed: 'Koşu beklenmeyen bir hatayla bitti.',
}
export const endReason = (code: string | undefined) => (code ? endReasons[code] ?? endReasons.failed! : null)

/** Why the promise has this result, in numbers. */
export function evidence(v: Verdict): string {
  if (v.result === 'untested')
    return untestedReasons[v.reason ?? ''] ?? endReasons[v.reason ?? ''] ?? 'Kanıt yetersiz.'
  const unit = promises[v.promise]?.unit
  const parts: string[] = []
  const isLate = v.took_ms !== undefined && v.limit_ms !== undefined && v.took_ms > v.limit_ms
  if (v.took_ms !== undefined && v.limit_ms !== undefined)
    parts.push(
      v.promise === 'never_stops'
        ? `En uzun ara ${formatSpan(v.took_ms)}, sınır ${formatSpan(v.limit_ms)}.`
        : `${formatSpan(v.took_ms)} sürdü, sınır ${formatSpan(v.limit_ms)}.`,
    )
  else if (v.took_ms !== undefined) parts.push(`${formatSpan(v.took_ms)} bekledi.`)
  if (v.result === 'broken') {
    if (unit) parts.push(`${formatNumber(v.checked)} ${unit} denetlendi, ${formatNumber(v.broken)} tanesinde bozuldu.`)
    else if (v.took_ms === undefined) parts.push('Beklenen olmadı.')
    else if (!isLate) parts.push('Bir kanal hiç sürmedi.')
  } else if (v.known > 0) {
    parts.push(`${formatNumber(v.known)} kişi yazılı sınırın içinde aynı mesajı birden çok kez aldı veya sonucu belirsiz kaldı.`)
  } else if (unit) {
    parts.push(`${formatNumber(v.checked)} ${unit} denetlendi, hepsi uygun.`)
  } else if (parts.length === 0) {
    parts.push('Denetlendi, uygun.')
  }
  if (v.undecided > 0) parts.push(`${formatNumber(v.undecided)} kişi ayırt edilemedi: izni, mesaj çıkarken değişti.`)
  if (v.planned_ms)
    parts.push(`Sistem ${formatSpan(v.planned_ms)} bekleyecekti, koşuda 20 saniyeye indirildi.`)
  if (v.is_leader_dead) parts.push("Ölenlerden biri lider worker'dı.")
  return parts.join(' ')
}

export const waitingTexts: Record<string, string> = {
  campaign: 'Kampanya hazırlanıyor',
  sending: 'Gönderim sürüyor',
  results: 'Gönderim bitti, son sonuçlar bekleniyor',
  audit: 'Sözler denetleniyor',
  cleanup: 'Arızalar kaldırılıyor, servisler açılıyor',
}

export const pauseReasons: Record<string, string> = {
  rate_limited: 'Provider yavaşlamamızı istedi',
  unavailable: 'Provider yanıt vermiyor',
  auth: 'Provider isteği kabul etmiyor',
}
const cancelReasons: Record<string, string> = {
  user: 'İptal edildi',
  content_rejected: 'Provider metni reddetti',
  request_rejected: 'Provider kampanyayı reddetti',
}

export const cancelText = (reason: string): string | undefined => cancelReasons[reason]

type ChannelNow = NonNullable<Run['numbers']>['channels'][number]
export function channelNow({ status, counts, wait, cancel_reason }: ChannelNow, isStopped: boolean): string {
  if (status === 'cancelling' || status === 'cancelled') return cancelReasons[cancel_reason ?? ''] ?? 'İptal edildi'
  if (counts.awaiting === 0 && counts.pending + counts.retry === 0) return 'Bitti'
  if (status === 'completed') return 'Sonuç bekleniyor'
  if (wait) return pauseReasons[wait.reason] ?? 'Bekliyor'
  // The numbers do not know that the worker of this channel is dead; the line does.
  if (isStopped && counts.pending + counts.retry > 0) return 'Gönderim durdu'
  return counts.pending > 0 ? 'Gönderiliyor' : 'Sonuç bekleniyor'
}

/** What happened, or null for a kind that this screen does not know. */
export function eventText(event: RunEvent, titleOfFault: (id: string) => string): string | null {
  const channel = event.channel ? channelNames[event.channel] : 'Gönderim'
  const fault = event.fault
    ? `${event.channel ? `${channel}: ` : ''}${titleOfFault(event.fault)}`
    : 'Arıza'
  const service = event.service ?? 'Servis'
  switch (event.kind) {
    case 'run_started':
      return 'Koşu başladı'
    case 'campaign_ready':
      return 'Kampanya hazır'
    case 'launched':
      return 'Kampanya başlatıldı'
    case 'channel_waits':
      return `${channel} bekliyor: ${(pauseReasons[event.reason ?? ''] ?? 'nedeni bilinmiyor').replace('Provider', 'provider')}`
    case 'channel_ended':
      return `${channel} gönderimi bitti`
    case 'channel_cancelled':
      return `${channel} iptal edildi`
    case 'fault_started':
      return `${fault} başladı`
    case 'fault_ended':
      return `${fault} bitti`
    case 'first_effect':
      return `${fault}, ilk etkisi görüldü`
    case 'asked':
      return `${channel} sonucu provider'a soruldu`
    case 'resumed':
      return `${channel} gönderimi yeniden başladı`
    case 'service_died':
      return `${service} kapandı`
    case 'container_started':
      return `${service} açılıyor`
    case 'service_ready':
      return `${service} hazır`
    case 'job_interrupted':
      return 'Bir iş yarım kaldı'
    case 'job_rescued':
      return 'Yarım kalan iş kurtarıldı'
    case 'leader_changed':
      return 'Lider worker değişti'
    case 'ai_failed':
      return 'AI hatası ekranda göründü'
    case 'retried':
      return '"Tekrar dene" kullanıldı'
    case 'promises_checked':
      return 'Sözler denetlendi'
    case 'run_ended':
      return 'Koşu bitti'
    default:
      return null
  }
}

export const isOfFault = ({ kind }: RunEvent) => kind === 'fault_started' || kind === 'service_died'

export function headline(run: Pick<Run, 'status' | 'promises' | 'result' | 'reason'>): string {
  const count = (result: Result) => run.promises.filter((p) => p.result === result).length
  if (run.status === 'stopped') return run.reason ? 'Koşu yarıda kaldı' : 'Koşu durduruldu'
  switch (run.result) {
    case 'broken':
      return `${count('broken')} söz bozuldu`
    case 'untested':
      return `${count('untested')} söz denenemedi, bozulan yok`
    case 'known_limit':
      return 'Bozulan söz yok, bilinen bir sınır görüldü'
    case 'kept':
      return `${run.promises.length} sözün hepsi tutuldu`
    default:
      return 'Koşu bitti'
  }
}

export const summaryResult = ({ status, result }: RunSummary) =>
  status === 'running' ? 'Sürüyor' : result ? resultNames[result] : 'Durduruldu'

/** "16 tutuldu, 1 bilinen sınır, 1 denenmedi" */
export const countResults = (runs: RunSummary[]) =>
  results
    .map((result) => [runs.filter((r) => r.result === result).length, resultNames[result]] as const)
    .filter(([n]) => n > 0)
    .map(([n, name]) => `${n} ${name.toLocaleLowerCase('tr')}`)
    .join(', ')

export const blockerTexts: Record<string, { title: string; text: string }> = {
  run_active: { title: 'Bir koşu sürüyor', text: 'O bitince yenisi başlatılabilir.' },
  campaign_active: {
    title: 'Başka bir kampanya sürüyor',
    text: 'Arızalar onu da etkilerdi. Gönderimi bitince koşu başlatılabilir; bu ekran kendisi yenilenir.',
  },
}

export function startError(error: Error): string {
  if (answerLost(error)) return 'Yanıt alınamadı. Tekrar deneyebilirsin, koşu iki kez başlamaz.'
  const code = error instanceof ApiError ? error.code : ''
  if (code === 'docker_unavailable') return "Docker'a erişim yok, servis öldüren arıza denenemez."
  if (code === 'run_not_active') return 'Koşu zaten bitmiş.'
  if (code === 'too_many_faults') return 'Bir koşuda en fazla 20 arıza olabilir.'
  const blocker = blockerTexts[code]
  return blocker ? `${blocker.title}. ${blocker.text}` : 'İşlem yapılamadı. Sayfayı yenileyip tekrar dene.'
}

/** Seconds as "1:05". */
export const clock = (seconds: number) => {
  const whole = Math.max(0, Math.floor(seconds))
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`
}
