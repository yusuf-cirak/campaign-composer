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
import { send } from './sending'
import { type Step, state, writeEmail, writeSms } from './steps'

export type ActionName = 'create' | 'acknowledge-unsupported' | 'retry'

export type Scenario = {
  label: string
  group: 'Hazırlık' | 'Takip' | 'Ortak'
  steps: () => Step[]
  list?: () => CampaignList
  /** What each kind of request sets in motion. Requests without an entry change nothing. */
  on?: Partial<Record<ActionName, () => Step[]>>
  /** The first request of this kind gets no answer, though the server did its work. */
  losesFirstAnswer?: 'create' | 'launch'
  /** Another tab changes the campaign just before this tab's first change arrives. */
  otherTab?: Partial<Campaign>
}

const MINUTE = 60_000

const thinking = (over = generation('rule', { status: 'running' })) =>
  campaign('generating', {
    generation: over,
    audience: null,
    channels: [],
  })

const writing = (run = 1, over: Partial<Campaign> = {}, restarted = false) =>
  campaign('ready', {
    version: 2,
    generation: generation('content', { status: 'running', run, restarted }),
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

const writeBoth = (over: Partial<Campaign> = {}, run = 1): Step[] => [
  state(writing(run, over)),
  { do: 'reset', run, wait: 900 },
  ...writeSms(run),
  ...writeEmail(run),
  state(ready({ generation: generation('content', { run }), ...over }), 300),
]

export const prepare = (): Step[] => {
  const [first, ...rest] = writeBoth()
  return [
    state(thinking(generation('rule', { status: 'queued', run: 0 }))),
    state(thinking(), 300),
    ...(first ? [{ ...first, wait: 1_500 }] : []),
    ...rest,
  ]
}

const unsupported = {
  audience: { ...audience, unsupported: ['Hava durumu yağmurlu olan şehirler'] },
}

const WORST_URL =
  'https://magaza.example/kampanyalar/yaz-sonu-indirimi?utm_source=crm&utm_medium=email&utm_campaign=yaz_sonu_sepet_hatirlatma'
const WORST_PROMPT = `Afyonkarahisar'da yaşayan ve ${WORST_URL} sayfasına bakıp almayanlara 🎉 duyur; konu satırında "yalnızca bugün" geçsin, ücretsiz kargodan söz etme, teklif ayın son günü bitsin.`

/** The longest, shortest and largest values a real campaign can carry, all at once. */
const worst = () =>
  ready({
    prompt: WORST_PROMPT,
    audience: {
      ...audience,
      description:
        "Afyonkarahisar, Kahramanmaraş veya Çanakkale'de yaşayan, 25-40 yaş arası, son 30 günde sepetine en az 3 ürün ekleyen, son 60 günde ayakkabı veya çanta kategorisinden en az 2 kez alışveriş yapan ve son 7 günde hiç satın alma yapmayan kadın müşteriler.",
      unique_recipients: 1_250_000,
      include_blocked: true,
      unsupported: [
        'son_90_gunluk_hareketli_ortalama_musteri_yasam_boyu_degeri yüksek olanlar',
        'Hava durumu yağmurlu olan şehirler',
      ],
      unsupported_acknowledged: true,
    },
    channels: [
      sms({
        recipients: 1,
        blocked: [{ reason: 'reason_from_the_future', count: 1 }],
        content: {
          ...smsContent,
          text: `Bugün %15 indirim: ${WORST_URL.replace('https://', '')}`,
          issues: [{ field: 'text', code: 'discount_changed', severity: 'warning' }],
        },
      }),
      email({
        recipients: 1_250_000,
        blocked: [{ reason: 'mailbox_not_found', count: 104_128 }],
        content: {
          ...emailContent,
          subject: "Muvaffakiyetsizleştiricileştiriveremeyebileceklerimizden misiniz? %15 indirim",
          heading: 'A',
          paragraphs: Array.from({ length: 6 }, () => `Merhaba {{first_name}}, ${WORST_URL}`),
          button_text: 'Sepetime geri dön ve %15 indirimimi hemen kullan',
          button_url: WORST_URL,
          issues: [{ field: 'subject', code: 'code_from_the_future', severity: 'warning' }],
        },
      }),
    ],
  })

const everybody = { ...audience, everyone: true, description: 'Bütün müşteriler.' }

/** Shows this state, then lets the sending go on from it. */
const goesOn = (campaign: Campaign): Step[] => [state(campaign), ...send(campaign, Date.now())]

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
  'butun-musteriler': {
    label: 'Bütün müşteriler',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          audience: { ...everybody, unsupported_acknowledged: false },
          channels: [sms({ content: null }), email({ content: null })],
        }),
      ),
    ],
    on: {
      'acknowledge-unsupported': () =>
        writeBoth({ audience: { ...everybody, unsupported_acknowledged: true } }),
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
  'en-kotu-veri': {
    label: 'En kötü gerçekçi veri',
    group: 'Hazırlık',
    list: () =>
      campaignList(50).map((item, i) => ({
        ...item,
        prompt: [WORST_PROMPT, 'SMS at', `👟 ${WORST_URL}`][i % 3] ?? '',
        channels: item.channels.map((c, j) => ({ ...c, target: j === 0 ? 1 : 1_250_000 })),
      })),
    steps: () => [state(worst())],
  },
  'kapali-adresler': {
    label: 'Kapalı adresler',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          channels: [
            sms({
              blocked: [
                { reason: 'landline', count: 96 },
                { reason: 'invalid_format', count: 21 },
                { reason: 'unknown_number', count: 67 },
              ],
            }),
            email({ blocked: [{ reason: 'mailbox_not_found', count: 128 }] }),
          ],
        }),
      ),
    ],
  },
  'eksik-metin': {
    label: 'Eksik metin',
    group: 'Hazırlık',
    steps: () => [state(ready({ channels: [sms({ content: null }), email()] }))],
  },
  uyarilar: {
    label: 'Bütün uyarılar',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          audience: {
            ...audience,
            everyone: true,
            description: 'İzin veren bütün müşteriler.',
            include_blocked: true,
            unsupported: ['Kedisi olan müşteriler'],
            unsupported_acknowledged: true,
          },
          channels: [
            sms({
              content: {
                ...smsContent,
                text: smsContent.text.replace('%15', '%20'),
                issues: [{ field: 'text', code: 'discount_changed', severity: 'warning' }],
              },
            }),
            email({
              content: {
                ...emailContent,
                paragraphs: [
                  '<img src=x onerror="document.title=1"><b>Merhaba</b> {{first_name}}',
                  ...Array.from({ length: 8 }, () => emailContent.paragraphs[0] ?? ''),
                ],
              },
            }),
          ],
        }),
      ),
    ],
  },
  'talimat-basarisiz': {
    label: 'Talimat başarısız',
    group: 'Hazırlık',
    steps: () => [
      state(
        ready({
          generation: generation('sms_revision', { status: 'failed', error: 'truncated' }),
        }),
      ),
    ],
    on: { retry: () => [state(ready({ version: 4, generation: generation('sms_revision') }), 500)] },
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
          generation: generation('content', { status: 'failed', run: 2, error: 'provider_unavailable' }),
          channels: [sms({ content: null }), email({ content: null })],
        }),
      ),
    ],
    on: { retry: () => writeBoth({}, 3) },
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
      state(writing(2, {}, true), 2_500),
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
  suruyor: {
    label: 'Gönderim sürüyor',
    group: 'Takip',
    steps: () =>
      goesOn(
        sending(
          delivery(
            3_000,
            { delivered: 1_240, awaiting: 186, retry: 34, skipped: 22, failed: 41 },
            {
              reasons: [
                { status: 'skipped', reason: 'consent_revoked', count: 15 },
                { status: 'skipped', reason: 'rule_mismatch', count: 7 },
                { status: 'failed', reason: 'landline', count: 19 },
                { status: 'failed', reason: 'unreachable', count: 12 },
                { status: 'failed', reason: 'invalid_format', count: 10 },
              ],
            },
          ),
        ),
      ),
  },
  '429': {
    label: '429: limit doldu',
    group: 'Takip',
    steps: () =>
      goesOn(
        sending(
          delivery(3_000, partial, { wait: { reason: 'rate_limited', until: fromNow(45_000) } }),
        ),
      ),
  },
  '503': {
    label: '503: servis yanıt vermiyor',
    group: 'Takip',
    steps: () =>
      goesOn(
        sending(
          delivery(3_000, partial, { wait: { reason: 'unavailable', until: fromNow(30_000) } }),
        ),
      ),
  },
  '401': {
    label: '401: anahtar reddedildi',
    group: 'Takip',
    steps: () =>
      goesOn(
        sending(delivery(3_000, partial, { wait: { reason: 'auth', until: fromNow(MINUTE) } })),
      ),
  },
  'sistem-iptal': {
    label: 'Sistem iptal etti',
    group: 'Takip',
    steps: () =>
      goesOn(
        sending(
          delivery(
            3_000,
            { failed: 214, skipped: 2_786 },
            {
              status: 'cancelled',
              cancel_reason: 'content_rejected',
              reasons: [
                { status: 'failed', reason: 'content_rejected', count: 200 },
                { status: 'failed', reason: 'landline', count: 14 },
                { status: 'skipped', reason: 'cancelled', count: 2_786 },
              ],
            },
          ),
        ),
      ),
  },
  'kullanici-iptal': {
    label: 'Pazarlamacı iptal etti',
    group: 'Takip',
    steps: () =>
      goesOn(
        sending(
          delivery(
            3_000,
            { delivered: 612, awaiting: 88, skipped: 2_300 },
            {
              status: 'cancelled',
              cancel_reason: 'user',
              reasons: [{ status: 'skipped', reason: 'cancelled', count: 2_300 }],
            },
          ),
        ),
      ),
  },
  'iptal-yarisi': {
    label: 'İptal ederken kanal bitti',
    group: 'Takip',
    otherTab: {
      channels: [
        sms({ delivery: delivery(3_000, { delivered: 3_000 }, { status: 'completed' }) }),
        email({ delivery: delivery(5_000, { delivered: 1_850, awaiting: 240 }) }),
      ],
    },
    steps: () => [state(sending(delivery(3_000, partial)))],
  },
  'sifir-hedef': {
    label: 'SMS alacak kimse kalmadı',
    group: 'Takip',
    steps: () => goesOn(sending(delivery(0, {}, { status: 'completed' }))),
  },
  'butun-nedenler': {
    label: 'Bütün nedenler, iki kanal iptal',
    group: 'Takip',
    steps: () => [
      state(
        sending(
          delivery(
            1_250_000,
            { delivered: 1_000_001, awaiting: 1, retry: 1, skipped: 48_006, failed: 91_237, unconfirmed: 1_040 },
            {
              status: 'cancelling',
              cancel_reason: 'request_rejected',
              reasons: [
                { status: 'skipped', reason: 'consent_revoked', count: 33_000 },
                { status: 'skipped', reason: 'rule_mismatch', count: 14_000 },
                { status: 'skipped', reason: 'cancelled', count: 1_000 },
                { status: 'skipped', reason: 'address_blocked', count: 6 },
                { status: 'failed', reason: 'unreachable', count: 41_000 },
                { status: 'failed', reason: 'unknown_outcome', count: 29_000 },
                { status: 'failed', reason: 'expired', count: 20_900 },
                { status: 'failed', reason: 'recipient_rejected', count: 230 },
                { status: 'failed', reason: 'unrecognized_error', count: 60 },
                { status: 'failed', reason: 'unresolved_variable', count: 40 },
                { status: 'failed', reason: '63_new_provider_code', count: 7 },
                { status: 'unconfirmed', reason: 'no_result', count: 1_040 },
              ],
            },
          ),
          delivery(
            2,
            { failed: 1, skipped: 1 },
            {
              status: 'cancelled',
              cancel_reason: 'content_rejected',
              reasons: [
                { status: 'failed', reason: 'content_rejected', count: 1 },
                { status: 'skipped', reason: 'cancelled', count: 1 },
              ],
            },
          ),
        ),
      ),
    ],
  },
  'sonuc-bekleyen': {
    label: 'Bitti, sonuç bekleniyor',
    group: 'Takip',
    steps: () =>
      goesOn(
        campaign('completed', {
          channels: [
            sms({ delivery: delivery(3_000, { delivered: 2_970, unconfirmed: 30 }, { status: 'completed', reasons: [{ status: 'unconfirmed', reason: 'no_result', count: 30 }] }) }),
            email({ delivery: delivery(5_000, { delivered: 4_700, awaiting: 300 }, { status: 'completed' }) }),
          ],
        }),
      ),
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
    steps: () =>
      goesOn(
        campaign('sending', {
          audience: { ...audience, unique_recipients: 3_000 },
          channels: [sms({ delivery: delivery(3_000, partial) }), email({ enabled: false })],
        }),
      ),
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
    losesFirstAnswer: 'create',
    steps: () => [state(ready())],
  },
  'baslatma-yaniti-kayboldu': {
    label: 'Başladı, yanıt kayboldu',
    group: 'Ortak',
    losesFirstAnswer: 'launch',
    steps: () => [state(ready())],
  },
  'eski-version': {
    label: 'Eski version: email değişmiş',
    group: 'Ortak',
    otherTab: {
      channels: [
        sms(),
        email({ content: { ...emailContent, subject: 'Diğer sekmede yazılan konu' } }),
      ],
    },
    steps: () => [state(ready())],
  },
  'ayni-metin': {
    label: 'Eski version: SMS değişmiş',
    group: 'Ortak',
    otherTab: {
      channels: [sms({ content: { ...smsContent, text: 'Diğer sekmede yazılan SMS' } }), email()],
    },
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
    label: '50 kampanya',
    group: 'Ortak',
    list: () => campaignList(50),
    steps: () => [state(ready())],
  },
} satisfies Record<string, Scenario>

export type ScenarioName = keyof typeof scenarios
export const isScenarioName = (value: string | null): value is ScenarioName =>
  value !== null && Object.hasOwn(scenarios, value)
