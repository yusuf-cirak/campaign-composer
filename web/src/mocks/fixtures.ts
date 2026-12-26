import type { Campaign, CampaignList, CampaignStatus, Meta } from '@/api/schema'

type ChannelState = Campaign['channels'][number]
type Sms = Extract<ChannelState, { channel: 'sms' }>
type Email = Extract<ChannelState, { channel: 'email' }>
type Delivery = NonNullable<ChannelState['delivery']>
type Counts = Delivery['counts']

const MINUTE = 60_000
export const fromNow = (ms: number) => new Date(Date.now() + ms).toISOString()

export const PROMPT =
  "Son 30 günde sepetine ürün ekleyip satın almayan İstanbul'daki müşterilere %15 indirim duyur, samimi bir dille yaz."

export const smsContent: NonNullable<Sms['content']> = {
  text: "Sepetindeki ürünler seni bekliyor! Bu hafta %15 indirimle tamamla: magaza.example/sepet",
  opt_out_text: ' Ret: RET 4607',
  issues: [],
}

export const emailContent: NonNullable<Email['content']> = {
  subject: 'Sepetindeki ürünlerde %15 indirim',
  heading: 'Sepetin hâlâ seni bekliyor',
  paragraphs: [
    'Merhaba {{first_name}}, geçen günlerde beğenip sepetine eklediğin ürünleri senin için ayırdık.',
    'Bu hafta sonuna kadar siparişini tamamlarsan %15 indirim kazanıyorsun.',
  ],
  button_text: 'Sepetime dön',
  button_url: 'https://magaza.example/sepet',
  opt_out_text: 'Bu emailleri almak istemiyorsan aboneliğini buradan kapatabilirsin.',
  issues: [],
}

export const audience: NonNullable<Campaign['audience']> = {
  description:
    "İstanbul'da yaşayan, son 30 günde sepetine en az 1 ürün ekleyen ve son 30 günde hiç satın alma yapmayan müşteriler.",
  everyone: false,
  unique_recipients: 6_200,
  include_blocked: false,
  unsupported: [],
  unsupported_acknowledged: false,
}

export const sms = (over: Partial<Sms> = {}): Sms => ({
  channel: 'sms',
  enabled: true,
  recipients: 3_000,
  blocked: [{ reason: 'landline', count: 7 }],
  content: smsContent,
  delivery: null,
  ...over,
})

export const email = (over: Partial<Email> = {}): Email => ({
  channel: 'email',
  enabled: true,
  recipients: 5_000,
  blocked: [{ reason: 'mailbox_not_found', count: 12 }],
  content: emailContent,
  delivery: null,
  ...over,
})

export const generation = (
  kind: NonNullable<Campaign['generation']>['kind'],
  over: Partial<NonNullable<Campaign['generation']>> = {},
): NonNullable<Campaign['generation']> => ({
  id: `gen-${kind}`,
  kind,
  status: 'succeeded',
  run: 1,
  error: null,
  ...over,
})

export function campaign(status: CampaignStatus, over: Partial<Campaign> = {}): Campaign {
  const launched = ['queued', 'sending', 'completed'].includes(status)
  return {
    id: 'demo',
    prompt: PROMPT,
    status,
    version: 1,
    created_at: fromNow(-20 * MINUTE),
    launched_at: launched ? fromNow(-10 * MINUTE) : null,
    finished_at: status === 'completed' ? fromNow(-MINUTE) : null,
    server_time: fromNow(0),
    rejection_reason: null,
    failure: null,
    generation: generation('content'),
    audience,
    channels: [sms(), email()],
    ...over,
  }
}

/** Everyone not listed in `counts` is still waiting for a first attempt. */
export function delivery(
  target: number,
  counts: Partial<Omit<Counts, 'pending'>>,
  over: Partial<Delivery> = {},
): Delivery {
  const placed = Object.values(counts).reduce((sum, n) => sum + n, 0)
  if (placed > target) throw new Error(`counts exceed target ${target}`)
  return {
    status: 'sending',
    target,
    counts: {
      delivered: 0,
      awaiting: 0,
      retry: 0,
      skipped: 0,
      failed: 0,
      unconfirmed: 0,
      ...counts,
      pending: target - placed,
    },
    reasons: [],
    wait: null,
    pause: null,
    ...over,
  }
}

export const meta: Meta = {
  mode: 'test',
  model: 'mock',
  example_prompts: [
    { title: 'Terk edilen sepet', text: PROMPT },
    {
      title: 'Uzun süredir gelmeyenler',
      text: 'Son 90 günde alışveriş yapmayan 25-40 yaş arası müşterilere geri dönüş kampanyası hazırla.',
    },
    {
      title: 'Kadın ayakkabı alanlar',
      text: 'Son 60 günde ayakkabı alan kadın müşterilere yeni sezonu email ile duyur.',
    },
  ],
  example_instructions: {
    audience: ['Yalnızca kadın müşteriler', 'Son 7 günü al'],
    sms: ['Daha kısa yaz', 'Daha resmi bir dil kullan'],
    email: ['Konuyu merak uyandıracak şekilde değiştir', 'Paragrafları kısalt'],
  },
}

const listStatuses: CampaignStatus[] = ['sending', 'ready', 'completed', 'rejected', 'failed']

export function campaignList(length: number): CampaignList {
  return Array.from({ length }, (_, i) => {
    const status = listStatuses[i % listStatuses.length] ?? 'ready'
    const prepared = status === 'sending' || status === 'completed'
    return {
      id: i === 0 ? 'demo' : `demo-${i}`,
      prompt: PROMPT,
      status,
      created_at: fromNow(-(i + 1) * 45 * MINUTE),
      channels: [
        { channel: 'sms', target: prepared ? 3_000 : null },
        { channel: 'email', target: prepared ? 5_000 : null },
      ],
      decide_by: i === 0 ? fromNow(20 * 60 * MINUTE) : null,
    }
  })
}
