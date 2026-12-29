import { ApiError } from '@/api/client'
import type { Campaign } from '@/api/schema'

export const channelNames = { sms: 'SMS', email: 'Email' } as const

const generationErrors: Record<string, string> = {
  provider_unavailable: 'AI servisi yanıt vermedi.',
  truncated: 'AI yanıtı yarıda kesildi.',
  refused: 'AI bu metni yazmayı reddetti.',
  invalid_output: 'AI yanıtı kurallara uymadı.',
  budget_exhausted: 'Günlük AI bütçesi doldu. Yarın tekrar dene.',
  interrupted: 'AI yazarken işlem yarıda kaldı.',
}

export const generationError = (code: string | null | undefined) =>
  generationErrors[code ?? ''] ?? 'Beklenmeyen bir hata oldu.'

/** The server may have acted even though its answer never came. */
export const answerLost = (error: Error) => !(error instanceof ApiError) || error.status >= 500

export function requestError(error: Error): string {
  if (answerLost(error)) return 'Sunucudan yanıt alınamadı. Tekrar deneyebilirsin, işlem iki kez yapılmaz.'
  if (error instanceof ApiError && error.status === 429)
    return 'Kısa sürede çok fazla istek gönderdin. Bir dakika sonra tekrar dene.'
  if (error instanceof ApiError && error.code === 'generation_in_progress')
    return 'AI başka bir sekmede yazmaya başladı. Bitince tekrar dene.'
  if (error instanceof ApiError && error.code === 'test_mode_example_only')
    return 'Test modunda yalnızca örnekler çalışır. Yazdığın metin duruyor; aşağıdaki örneklerden birini seçebilirsin.'
  if (error instanceof ApiError && error.code === 'not_editable')
    return 'Bu kampanya artık değiştirilemez. Aynı istekle yeni bir kampanya hazırlayabilirsin.'
  if (error instanceof ApiError && error.code === 'not_launchable')
    return 'Kampanya bu haliyle başlatılamaz. Kitleyi ve metinleri yeniden kontrol et.'
  if (error instanceof ApiError && error.status === 409)
    return 'Kampanya bu arada değişti. Güncel hali ekranda.'
  return 'İşlem yapılamadı. Sayfayı yenileyip tekrar dene.'
}

const blockReasons: Record<string, string> = {
  landline: 'Sabit hat, SMS alamaz',
  invalid_format: 'Geçersiz numara biçimi',
  unknown_number: 'Numara bilinmiyor, iki kampanyada ulaşılamadı',
  mailbox_not_found: 'Var olmayan email adresi',
}
export const blockReason = (code: string) => blockReasons[code] ?? 'Ulaşılamayan adres'

const number = new Intl.NumberFormat('tr-TR')
export const formatNumber = (n: number) => number.format(n)

const date = new Intl.DateTimeFormat('tr-TR', {
  day: 'numeric',
  month: 'long',
  hour: '2-digit',
  minute: '2-digit',
})
export const formatDate = (iso: string) => date.format(new Date(iso))

export const needsAcknowledgement = ({ audience }: Campaign) =>
  !!audience &&
  (audience.everyone || audience.unsupported.length > 0) &&
  !audience.unsupported_acknowledged
