import type { Run, ScenarioMeta } from '@/api/scenario'
import { deliveryStatusNames, reasonText } from './delivery'
import { channelNames, formatNumber } from './messages'
import { cancelText, formatSpan, pauseReasons } from './scenario-texts'

type Verdict = Run['promises'][number]
export type Group = Verdict['groups'][number]
export type Item = Group['items'][number]
export type Step = NonNullable<Item['steps']>[number]

/** What the promise means and what it is checked against, in the words of somebody who sees it first. */
const explanations: Record<string, string> = {
  nobody_lost:
    "Seçilen herkesin sonu bellidir ve provider'ın kaydıyla aynıdır. Kişiler tek tek eşleştirilir, yalnızca toplamlara bakılmaz.",
  no_second_message:
    "Aynı adrese aynı kanaldan ikinci istek yalnızca ilki \"telefona ulaşılamadı\" ile bittiyse haklıdır. Bir kişinin hem SMS hem email alması çift mesaj değildir.",
  numbers_match: 'Gönderim satırları, sayaçlar ve ekranda gösterilen sayılar birbiriyle karşılaştırılır.',
  consent_respected:
    'Her mesajın gönderim anı, kişinin izninin kapandığı anla karşılaştırılır. İzinler koşu boyunca değişmeye devam eder.',
  within_speed:
    "Provider her isteğin saatini ve kişi sayısını yazar; en yoğun saniye bu kayıttan bulunur. Üç worker birlikte çalışırken de sınır kanal başına tektir. Provider da aynı sınırı uygular: erken gelen isteği 429 ile geri çevirir, mesaj sonra gider.",
  launched_once:
    'Koşu başlatma isteğini aynı anda iki kez, gönderim sürerken bir kez daha yollar. Biri kampanyayı başlatır, diğerleri reddedilir.',
  completes_itself: 'Kampanya, koşu onu iptal etmeden kendi başına "tamamlandı" durumuna gelir.',
  nobody_failed: 'Bu arızayı gören hiç kimse, arıza yüzünden "başarısız" yazılıp bırakılmaz.',
  waits_as_asked: "Provider 429 yanıtında ne kadar bekleneceğini yazar. Süre bazen saniye, bazen tarih olarak gelir. Sonraki istek o andan önce çıkmaz.",
  resumes: 'Süre, son arızanın bitişinden kanalda kabul edilen ilk isteğe kadar ölçülür.',
  waits_openly: 'Provider bizi reddederken kampanya iptal edilmez; kanal bekler ve ekran nedenini yazar.',
  found_by_asking:
    "Provider mesajı kabul etti ama yanıt sisteme ulaşmadı. Sistem mesajı yeniden göndermek yerine provider'a sorar.",
  results_found:
    "Teslim bildirimi gelmeyen her istek provider'a sorulur. Sistemin ilk soruyu doğru zamana koyduğu da denetlenir.",
  at_most_three:
    'Aynı mesajın aynı kanaldan kaç kez gittiği sayılır: ilk gönderim ve yanıtsız kaldığı için en fazla 2 tekrar. SMS ve email ayrı sayılır; yani "3" sayısı 2 SMS ve 1 email demek değildir. 2 veya 3 mesaj bilinen sınırdır, 4 mesaj sözü bozar.',
  only_they_fail: "Provider'ın reddettiği kişiler başarısız olur, aynı istekteki diğerleri etkilenmez.",
  only_this_channel_stops: 'Reddedilen kanal doğru nedenle iptal edilir, diğer kanal gönderimini bitirir.',
  spaced_retries: 'Telefonu kapalı kişi en az 5, 10 ve 20 saniye arayla yeniden denenir. Bu sırada diğer kişilere gönderim durmaz.',
  not_repeated: 'Sabit hatta giden SMS tekrar denenmez ve numara kampanyanın geri kalanında kapatılır.',
  consent_closes: "STOP yazan veya spam bildiren kişinin o kanaldaki izni mesajdan sonra kapanır.",
  waits_a_minute: 'İlk isteğin tamamı tanınmayan bir hatayla dönerse sorun metinde olabilir. Kanal devam etmeden önce bir dakika durur.',
  counted_once: 'Sistemin saydığı gönderim sayısı, provider\'ın kabul sayısıyla kişi kişi karşılaştırılır.',
  closing_stops_message: 'Koşu, sırada bekleyen kişilerin iznini kapatır. Bu kişilere mesaj gitmemelidir.',
  goes_on: "Süre, servisin ölümünden (Postgres'te dönüşünden) kanalda kabul edilen ilk isteğe kadar ölçülür.",
  half_batch_settled: 'Ölen worker\'ın elindeki istek ve içindeki kişiler tek tek izlenir.',
  never_stops: 'Servis kapalıyken art arda giden iki istek arasındaki en uzun ara ölçülür.',
  missed_results_found: "api kapalıyken gelen teslim bildirimleri kaybolur. Bunlar provider'a sorularak bulunur.",
  cancel_stops_rest: 'İptal anından sonra istek çıkmaz, sırada bekleyen herkes "atlandı" olur.',
  campaign_ready: 'Arızaya rağmen kitle ve metinler hazırlanır.',
  no_needless_paid_call: 'Sahte AI gelen her çağrıyı yazar. Doğru yanıt alınmışken yapılan yeni çağrı gereksiz sayılır.',
  error_shown: 'Süre, bozulan çağrıdan hatanın ekranda görünmesine kadar ölçülür.',
  not_repeated_by_itself: 'Yanıtsız kalan çağrı ücretli olabilir. Onu yalnızca kullanıcı tekrarlatabilir.',
  retry_completes: 'Koşu, kullanıcı gibi "Tekrar dene"ye basar ve kampanyanın hazır olmasını bekler.',
  corrected_once: 'Bozuk yanıttan sonra tam bir düzeltme çağrısı yapılır ve kullanıcı hata görmez.',
  writing_restarts: "Süre, worker'ın ölümünden metin için yapılan yeni çağrıya kadar ölçülür.",
}
export const explain = (promise: string): string | undefined => explanations[promise]

/** Read after the number: "299 kişiye 1 mesaj gitti". */
const groupTexts: Record<string, string> = {
  lost: "kişinin sonu yok veya provider'ın kaydıyla çelişiyor",
  stranger: "kişi provider'da var, bizde yok",
  target_differs: 'kanalın hedefi kişi sayısına uymuyor',
  delivered: 'kişiye mesaj ulaştı',
  failed: "kişi, provider'ın bildirdiği nedenle başarısız",
  skipped: 'kişi atlandı, mesaj gitmedi',
  judged_elsewhere: 'kişi arızanın kendi sözünde denetlendi',
  needless_second: 'kişiye gereksiz ikinci mesaj gitti',
  one_message: 'kişiye 1 mesaj gitti',
  allowed_repeat: 'kişi telefonuna ulaşılamadığı için yeniden denendi',
  rows_differ: 'sayıda gönderim satırları sayaca uymuyor',
  screen_differs: 'sayıda ekran sayaca uymuyor',
  rows_match: 'sayıda gönderim satırları ile sayaç aynı',
  screen_matches: 'sayıda sayaç ile ekran aynı',
  closed_before: 'mesaj, izin kapandıktan sonra gitti',
  consent_open: 'mesaj, izin açıkken gitti',
  stopped_by_consent: 'kişinin izni kapandı, mesaj gitmedi',
  closed_on_the_way: 'mesajda izin, istek yoldayken değişti',
  over_limit: 'kanal bir saniyede 100 mesajı aştı',
  within_limit: 'kanal en yoğun saniyesinde sınırı aşmadı',
  refused_for_speed: 'istek bir saniye dolmadan geldi, provider 429 ile geri çevirdi, sonra yeniden gönderildi',
  launched_again: 'onay kampanyayı yeniden başlattı',
  launched_first: 'onay kampanyayı başlattı',
  refused_again: 'tekrar gelen onay reddedildi',
  completed: 'kampanya kendiliğinden tamamlandı',
  not_completed: 'kampanya tamamlanmadı',
  gave_up: 'kişi arıza yüzünden bırakıldı',
  no_result: 'kişinin sonucu gelmedi',
  refused_by_plan: 'kişiyi başka bir arıza reddetti',
  too_early: 'istek, izin verilen andan önce çıktı',
  waited_seconds: 'istek, saniye olarak verilen süreyi bekledi',
  waited_until_date: 'istek, tarih olarak verilen ana kadar bekledi',
  too_late: 'kez sınır aşıldı',
  never_again: 'kez hiç sürmedi',
  in_time: 'kez süresinde sürdü',
  nobody_left: 'kanalda gönderilecek kimse kalmamıştı',
  cancelled: 'kanal iptal edildi',
  silent: 'kanal nedenini yazmadan bekledi',
  not_cancelled: 'kanal iptal edilmedi',
  reason_shown: 'kanal neden beklediğini yazdı',
  not_found: 'isteğin sonucu bulunamadı',
  found_by_asking: 'isteğin sonucu sorularak bulundu',
  planned_wrong: 'okumada ilk soru yanlış zamana konmuştu',
  planned_right: 'okumada ilk soru doğru zamandaydı',
  two_messages: 'kişiye aynı mesaj 2 kez gitti',
  three_messages: 'kişiye aynı mesaj 3 kez gitti',
  more_messages: 'kişiye aynı mesaj 4 veya daha çok kez gitti',
  wrong_result: 'kişinin yazılan sonucu, mesaj geç işlendiği için eskimiş',
  not_hit: 'kişiye arıza denk gelmedi',
  refused_not_failed: 'reddedilen kişi başarısız yazılmadı',
  refused_and_failed: 'reddedilen kişi başarısız yazıldı',
  cancelled_wrong: 'kanal gerektiği gibi iptal edilmedi',
  stopped_too: 'diğer kanal da durdu',
  cancelled_right: 'kanal doğru nedenle iptal edildi',
  went_on: 'diğer kanal gönderimini bitirdi',
  retried_early: 'kişi erken yeniden denendi',
  fourth_repeat: 'kişi 3 tekrardan fazla denendi',
  others_waited: 'kez diğer kişiler bekledi',
  reached_on_retry: 'kişiye tekrar denemede ulaşıldı',
  not_reached: 'kişiye tekrarlara rağmen ulaşılamadı',
  one_try: 'kişi bir kez denendi',
  tried_again: 'kişi bir kezden farklı denendi',
  address_open: 'kişinin adresi açık kaldı',
  one_try_closed: 'kişi bir kez denendi ve adresi kapatıldı',
  consent_still_open: 'kişinin izni açık kaldı',
  consent_closed: 'kişinin izni mesajdan sonra kapandı',
  did_not_wait: 'kanal beklemedi',
  waited_a_minute: 'kanal en az bir dakika bekledi',
  counted_wrong: 'kişinin gönderim sayısı yanlış',
  counted_right: 'kişinin gönderim sayısı doğru',
  not_stopped: 'kişi atlanmadı',
  skipped_in_time: 'kişi zamanında atlandı',
  sent_anyway: 'kişiye mesaj yine de gitti; izni bu arada yeniden açılmış olabilir',
  batch_unsettled: 'yarım istek doğru yoldan sonuçlanmadı',
  person_unsettled: 'kişi kayboldu veya iki kez gönderildi',
  asked_for_nothing: 'kez hiç gönderilmemiş istek soruldu',
  person_settled: 'kişi yarım istekten doğru sonuçla çıktı',
  nothing_to_ask: 'kanalda yarım kalan istek yoktu, yanlış soru sorulmadı',
  batch_settled: 'yarım istek doğru yoldan sonuçlandı',
  long_pause: 'kez gönderim sınırdan uzun durdu',
  short_pause: 'ara sınırın içinde',
  sent_after_cancel: 'istek iptalden sonra çıktı',
  still_waits: 'kişi atlanmadan kaldı',
  sent_before: 'kişiye mesaj iptalden önce gitmişti',
  not_ready: 'kampanya hazır olmadı',
  ready: 'kampanya hazır',
  needless_call: 'gereksiz çağrı',
  needed_call: 'gerekli çağrı',
  error_late: 'hata geç göründü',
  error_never: 'hata hiç görünmedi',
  wrong_repeats: 'kez reddedilen çağrının tekrar sayısı yanlış',
  error_in_time: 'hata süresinde göründü',
  repeated_by_itself: 'çağrı kendiliğinden tekrarlandı',
  not_repeated: 'yanıtsız çağrı tekrarlanmadan bırakıldı',
  not_corrected: 'yanıt gerektiği gibi düzelmedi',
  corrected: 'yanıt tek çağrıyla düzeldi',
}
export const groupText = (name: string): string => groupTexts[name] ?? name

const comparisons: Record<string, [string, string]> = {
  rows_match: ['satırlarda', 'sayaçta'],
  rows_differ: ['satırlarda', 'sayaçta'],
  screen_matches: ['sayaçta', 'ekranda'],
  screen_differs: ['sayaçta', 'ekranda'],
  target_differs: ['hedefte', 'bulunan'],
  counted_right: ['bizim sayımız', "provider'ın kaydı"],
  counted_wrong: ['bizim sayımız', "provider'ın kaydı"],
}

const statusNames: Record<string, string> = {
  ...deliveryStatusNames,
  target: 'Hedef',
  sending: 'Gönderiliyor',
  provider_sent: 'Sonuç bekleniyor',
  unknown: 'Yanıtı belirsiz',
  completed: 'Tamamlandı',
  cancelled: 'İptal edildi',
  cancelling: 'İptal ediliyor',
  ready: 'Hazır',
  queued: 'Sırada',
  rejected: 'Reddedildi',
}

/** One line about a person, a request, a channel or a number. */
export function itemText(group: string, { channel, status, reason, name, values, took_ms }: Item): string {
  const parts: string[] = []
  if (channel) parts.push(channelNames[channel])
  if (status) parts.push(statusNames[status] ?? status)
  if (reason) parts.push(reasonText(reason) ?? cancelText(reason) ?? reason)
  if (name && name !== 'first_question') parts.push(statusNames[name] ?? name)
  const head = parts.join(', ')
  let tail = ''
  if (values) {
    const labels = comparisons[group]
    if (name === 'first_question') {
      const [shortest = 0, longest = 0] = values
      tail = `sistem ${formatSpan(shortest)}${longest - shortest > 1000 ? `-${formatSpan(longest)}` : ''} sonra soracaktı`
    } else if (group === 'within_limit' || group === 'over_limit') tail = `en yoğun saniyede ${formatNumber(values[0] ?? 0)} mesaj`
    else tail = values.map((n, i) => `${labels?.[i] ? `${labels[i]} ` : ''}${formatNumber(n)}`).join(', ')
  } else if (took_ms !== undefined) tail = took_ms < 10_000 ? `${formatNumber(took_ms / 1000)} sn` : formatSpan(took_ms)
  return [head, tail].filter(Boolean).join(': ')
}

const results: Record<string, string> = {
  delivered: 'kişiye ulaştı',
  undelivered: 'ulaşmadı',
  failed: 'ulaşmadı',
  sent: 'sonucu belli değil',
  deferred: 'ertelendi',
  spamreport: 'ulaştı, spam bildirildi',
}
const approvalRefusals: Record<string, string> = {
  already_launched: 'kampanya zaten başlatılmış',
  stale_version: 'kampanya bu onaydan sonra değişmiş',
}
const callKinds: Record<string, string> = { rule: 'Kitle çağrısı', text: 'Metin çağrısı' }
const callOutcomes: Record<string, string> = {
  answered: 'yanıtlandı',
  refused: 'AI reddetti (529)',
  silent: 'AI yanıt vermedi',
  broken: 'AI bozuk yanıt verdi',
}

export function stepText({ kind, detail = '', code }: Step, meta: ScenarioMeta): string {
  switch (kind) {
    case 'accepted':
      return `Provider mesajı kabul etti, ${results[detail] ?? detail}${code ? ` (hata ${code})` : ''}`
    case 'requested': {
      if (detail === 'rate_limited' && code) return `İstek gitti, provider 429 verdi (Retry-After: ${code})`
      if (detail === 'accepted') return 'İstek gitti, provider kabul etti'
      if (detail === 'held') return 'İstek gitti, provider yanıtı bekletti'
      return `İstek gitti, arızaya denk geldi (${meta.faults.find((f) => f.kind === detail)?.title ?? detail})`
    }
    case 'asked':
      return `Provider'a soruldu, ${detail === 'found' ? 'mesajı biliyordu' : 'mesajı bilmiyordu'}`
    case 'consent_closed':
      return 'Kişinin izni kapandı'
    case 'consent_opened':
      return 'Kişinin izni açıldı'
    case 'allowed_again':
      return "Provider'ın istediği bekleme doldu"
    case 'obstacle_over':
      return 'Son engel kalktı'
    case 'sent_again':
      return 'Provider yeniden bir istek kabul etti'
    case 'waits':
      return `Ekranda yazan neden: ${pauseReasons[detail] ?? detail}`
    case 'died':
      return `${detail} kapandı`
    case 'ai_call':
      return `${callKinds[code ?? ''] ?? 'AI çağrısı'}: ${callOutcomes[detail] ?? detail}`
    case 'error_shown':
      return 'Hata ekranda göründü'
    case 'approved':
      if (detail === 'accepted') return 'Onay geldi, kampanya başladı'
      return `Onay geldi, reddedildi: ${approvalRefusals[code ?? ''] ?? code}`
    case 'retried':
      return '"Tekrar dene" kullanıldı'
    default:
      return kind
  }
}

/** What the groups with somebody in them say, in one line for the list of events. */
export const proofLine = ({ groups }: Verdict) =>
  groups
    .filter((g) => g.count > 0 && g.result !== '')
    .map((g) => `${formatNumber(g.count)} ${groupText(g.name)}`)
    .join(', ')
