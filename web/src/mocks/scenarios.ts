import type { Campaign, CampaignList } from '@/api/schema'
import {
  audience,
  campaign,
  campaignList,
  delivery,
  email,
  emailContent,
  fromNow,
  generation,
  sms,
  smsContent,
} from './fixtures'

/** One thing the pretend server does. `wait` counts from the previous step. */
export type Step = { wait?: number } & (
  | { do: 'state'; state: Campaign }
  | { do: 'draft'; run: number; field: string; delta: string }
  | { do: 'reset'; run: number }
  /** drop: streams close once. refuse: streams close, new ones get 502. mute: nothing is sent. */
  | { do: 'drop' | 'refuse' | 'mute' | 'recover' }
)

export type ActionName = 'create' | 'acknowledge-unsupported' | 'retry'

export type Scenario = {
  label: string
  group: 'Hazırlık' | 'Takip' | 'Ortak'
  steps: () => Step[]
  list?: () => CampaignList
  /** What each kind of request sets in motion. Requests without an entry change nothing. */
  on?: Partial<Record<ActionName, () => Step[]>>
  /** The first request to create a campaign gets no answer, though the server did its work. */
  losesFirstAnswer?: boolean
  /** Answer to every request that changes the campaign. */
  mutationError?: { status: number; code: string }
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const state = (state: Campaign, wait = 0): Step => ({ do: 'state', state, wait })

function write(run: number, field: string, text: string): Step[] {
  const chunks = text.match(/.{1,14}/gsu) ?? []
  return chunks.map((delta) => ({ do: 'draft', run, field, delta, wait: 90 }))
}

const writeSms = (run: number) => write(run, 'sms.text', smsContent.text)
const writeEmail = (run: number) => [
  ...write(run, 'email.subject', emailContent.subject),
  ...write(run, 'email.heading', emailContent.heading),
  ...emailContent.paragraphs.flatMap((p, i) => write(run, `email.paragraphs.${i}`, p)),
  ...write(run, 'email.button_text', emailContent.button_text),
]

const thinking = () =>
  campaign('generating', {
    generation: generation('rule', { status: 'running' }),
    audience: null,
    channels: [],
  })

const writing = (run = 1, over: Partial<Campaign> = {}) =>
  campaign('ready', {
    version: 2,
    generation: generation('content', { status: 'running', run }),
    channels: [sms({ content: null }), email({ content: null })],
    ...over,
  })

const ready = (over: Partial<Campaign> = {}) => campaign('ready', { version: 3, ...over })

const sending = (
  smsDelivery: ReturnType<typeof delivery>,
  emailDelivery = delivery(5_000, { delivered: 1_850, awaiting: 240, skipped: 9 }, {
    reasons: [{ status: 'skipped', reason: 'consent_revoked', count: 9 }],
  }),
) =>
  campaign('sending', {
    channels: [sms({ delivery: smsDelivery }), email({ delivery: emailDelivery })],
  })

const writeBoth = (over: Partial<Campaign> = {}): Step[] => [
  state(writing(1, over)),
  { do: 'reset', run: 1, wait: 900 },
  ...writeSms(1),
  ...writeEmail(1),
  state(ready(over), 300),
]

export const prepare = (): Step[] => {
  const [first, ...rest] = writeBoth()
  return [state(thinking()), ...(first ? [{ ...first, wait: 1_800 }] : []), ...rest]
}

const unsupported = {
  audience: { ...audience, unsupported: ['Hava durumu yağmurlu olan şehirler'] },
}

/** Both channels advance once a second until nobody is left. */
function progress(): Step[] {
  return Array.from({ length: 41 }, (_, i) => {
    const part = (target: number) => {
      const done = Math.round((target * i) / 40)
      const awaiting = i === 40 ? 0 : Math.min(done, Math.round(target * 0.04))
      const failed = Math.round((done - awaiting) * 0.01)
      return delivery(
        target,
        { delivered: done - awaiting - failed, awaiting, failed },
        {
          status: i === 40 ? 'completed' : 'sending',
          reasons: failed ? [{ status: 'failed', reason: 'address_invalid', count: failed }] : [],
        },
      )
    }
    return state(
      i === 40
        ? campaign('completed', {
            channels: [sms({ delivery: part(3_000) }), email({ delivery: part(5_000) })],
          })
        : sending(part(3_000), part(5_000)),
      1_000,
    )
  })
}

const partial = { delivered: 612, awaiting: 88, retry: 9 }

export const scenarios = {
  'sorunsuz-yazim': {
    label: 'Sorunsuz yazım',
    group: 'Hazırlık',
    steps: prepare,
  },
  'desteklenmeyen-kosul': {
    label: 'Desteklenmeyen koşul',
    group: 'Hazırlık',
    steps: () => [
      state(thinking()),
      state(
        ready({
          generation: generation('rule'),
          ...unsupported,
          channels: [sms({ content: null }), email({ content: null })],
        }),
        1_500,
      ),
    ],
    on: {
      'acknowledge-unsupported': () =>
        writeBoth({ audience: { ...unsupported.audience, unsupported_acknowledged: true } }),
    },
  },
  'sifir-kisi': {
    label: 'SMS için 0 kişi',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          audience: { ...audience, unique_recipients: 5_000 },
          channels: [sms({ recipients: 0, blocked: [], content: null }), email()],
        }),
      ),
    ],
  },
  'uzun-sms': {
    label: 'Uzun SMS',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          channels: [
            sms({
              content: {
                ...smsContent,
                text: `${smsContent.text} ${'Kaçırmaman için bir kez daha hatırlatalım. '.repeat(3)}`,
                issues: [{ field: 'text', code: 'too_long', severity: 'error' }],
              },
            }),
            email(),
          ],
        }),
      ),
    ],
  },
  'icerik-hatasi': {
    label: 'Metin üretilemedi',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          generation: generation('content', { status: 'failed', error: 'provider_unavailable' }),
          channels: [sms({ content: null }), email({ content: null })],
        }),
      ),
    ],
    on: { retry: () => writeBoth() },
  },
  'kural-hatasi': {
    label: 'Kitle üretilemedi',
    group: 'Hazırlık',
    steps: () => [
      state(
        campaign('failed', {
          failure: { stage: 'rule', code: 'provider_unavailable' },
          generation: generation('rule', { status: 'failed', error: 'provider_unavailable' }),
          audience: null,
          channels: [],
        }),
      ),
    ],
    on: { retry: prepare },
  },
  reddedilen: {
    label: 'Reddedilen istek',
    group: 'Hazırlık',
    steps: () => [
      state(
        campaign('rejected', {
          prompt: 'Bana bir makarna tarifi ver.',
          rejection_reason: 'Bu istek bir pazarlama kampanyası değil.',
          generation: generation('rule'),
          audience: null,
          channels: [],
        }),
      ),
    ],
  },
  'yarida-kalan': {
    label: 'Yazım yarıda kaldı',
    group: 'Hazırlık',
    steps: () => [
      state(writing()),
      { do: 'reset', run: 1 },
      ...writeSms(1).slice(0, 4),
      state(writing(2), 2_500),
      { do: 'reset', run: 2 },
      ...writeSms(2),
      ...writeEmail(2),
      state(ready(), 300),
    ],
  },
  hazirlaniyor: {
    label: 'Alıcılar hazırlanıyor',
    group: 'Takip',
    steps: () => [state(campaign('queued'))],
  },
  suruyor: { label: 'Gönderim sürüyor', group: 'Takip', steps: progress },
  '429': {
    label: '429: limit doldu',
    group: 'Takip',
    steps: () => [
      state(
        sending(
          delivery(3_000, partial, { wait: { reason: 'rate_limited', until: fromNow(45_000) } }),
        ),
      ),
    ],
  },
  '503': {
    label: '503: servis yanıt vermiyor',
    group: 'Takip',
    steps: () => [
      state(
        sending(
          delivery(3_000, partial, { wait: { reason: 'unavailable', until: fromNow(30_000) } }),
        ),
      ),
    ],
  },
  '401': {
    label: '401: anahtar reddedildi',
    group: 'Takip',
    steps: () => [
      state(
        sending(delivery(3_000, partial, { wait: { reason: 'auth', until: fromNow(MINUTE) } })),
      ),
    ],
  },
  'sistem-durdurdu': {
    label: 'Sistem durdurdu',
    group: 'Takip',
    steps: () => [
      state(
        sending(
          delivery(
            3_000,
            { ...partial, failed: 214 },
            {
              status: 'paused',
              reasons: [
                { status: 'failed', reason: 'content_rejected', count: 200 },
                { status: 'failed', reason: 'address_invalid', count: 14 },
              ],
              pause: {
                by: 'system',
                reason: 'content_rejected',
                affected: 200,
                paused_at: fromNow(-2 * HOUR),
                decide_by: fromNow(22 * HOUR),
              },
            },
          ),
        ),
      ),
    ],
  },
  'kullanici-durdurdu': {
    label: 'Pazarlamacı durdurdu',
    group: 'Takip',
    steps: () => [
      state(
        sending(
          delivery(3_000, partial, {
            status: 'paused',
            pause: {
              by: 'user',
              reason: 'user',
              affected: 0,
              paused_at: fromNow(-5 * MINUTE),
              decide_by: fromNow(24 * HOUR - 5 * MINUTE),
            },
          }),
        ),
      ),
    ],
  },
  'sonuc-bekleyen': {
    label: 'Bitti, sonuç bekleniyor',
    group: 'Takip',
    steps: () => [
      state(
        campaign('completed', {
          channels: [
            sms({ delivery: delivery(3_000, { delivered: 2_880, awaiting: 120 }, { status: 'completed' }) }),
            email({ delivery: delivery(5_000, { delivered: 4_700, awaiting: 300 }, { status: 'completed' }) }),
          ],
        }),
      ),
    ],
  },
  dogrulanamayan: {
    label: 'Doğrulanamayanlar',
    group: 'Takip',
    steps: () => [
      state(
        campaign('completed', {
          channels: [
            sms({
              delivery: delivery(
                3_000,
                { delivered: 2_960, unconfirmed: 40 },
                {
                  status: 'completed',
                  reasons: [{ status: 'unconfirmed', reason: 'no_result', count: 40 }],
                },
              ),
            }),
            email({ delivery: delivery(5_000, { delivered: 5_000 }, { status: 'completed' }) }),
          ],
        }),
      ),
    ],
  },
  'tek-kanal': {
    label: 'Tek kanal',
    group: 'Takip',
    steps: () => [
      state(
        campaign('sending', {
          audience: { ...audience, unique_recipients: 3_000 },
          channels: [sms({ delivery: delivery(3_000, partial) }), email({ enabled: false })],
        }),
      ),
    ],
  },
  'alici-hatasi': {
    label: 'Alıcılar hazırlanamadı',
    group: 'Takip',
    steps: () => [
      state(campaign('failed', { failure: { stage: 'expansion', code: 'expansion_failed' } })),
    ],
  },
  'baglanti-kopmasi': {
    label: 'Bağlantı koptu, döndü',
    group: 'Ortak',
    steps: () => [state(sending(delivery(3_000, partial))), { do: 'drop', wait: 3_000 }],
  },
  '502': {
    label: '502: sunucu 40 saniye yok',
    group: 'Ortak',
    steps: () => [
      state(sending(delivery(3_000, partial))),
      { do: 'refuse', wait: 3_000 },
      { do: 'recover', wait: 40_000 },
    ],
  },
  'susan-baglanti': {
    label: 'Bağlantı açık ama susuyor',
    group: 'Ortak',
    steps: () => [state(sending(delivery(3_000, partial))), { do: 'mute', wait: 1_000 }],
  },
  'yanit-kayboldu': {
    label: 'İstek gitti, yanıt kayboldu',
    group: 'Ortak',
    losesFirstAnswer: true,
    steps: () => [state(ready())],
  },
  'eski-version': {
    label: 'Eski version: 409',
    group: 'Ortak',
    mutationError: { status: 409, code: 'stale_version' },
    steps: () => [state(ready())],
  },
  'baska-sekme': {
    label: 'Başka sekmede değişiklik',
    group: 'Ortak',
    steps: () => [
      state(ready()),
      state(
        ready({
          version: 4,
          channels: [
            sms({ content: { ...smsContent, text: 'Sepetindeki ürünlerde %15 indirim: magaza.example' } }),
            email(),
          ],
        }),
        8_000,
      ),
    ],
  },
  'bos-gecmis': {
    label: 'Boş geçmiş',
    group: 'Ortak',
    list: () => [],
    steps: () => [state(ready())],
  },
  'uzun-gecmis': {
    label: '100 kampanya',
    group: 'Ortak',
    list: () => campaignList(100),
    steps: () => [state(ready())],
  },
} satisfies Record<string, Scenario>

export type ScenarioName = keyof typeof scenarios
export const isScenarioName = (value: string | null): value is ScenarioName =>
  value !== null && Object.hasOwn(scenarios, value)
