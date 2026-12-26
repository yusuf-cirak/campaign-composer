import * as z from 'zod'

// Mirrors docs/spec.md §8. Reason and issue codes stay open strings: an unknown code must
// not hide the whole campaign.
const instant = z.iso.datetime({ offset: true })
const count = z.int().nonnegative()

export const Channel = z.enum(['sms', 'email'])
export const CampaignStatus = z.enum([
  'generating',
  'ready',
  'queued',
  'sending',
  'completed',
  'rejected',
  'failed',
])

const issues = z.array(
  z.object({ field: z.string(), code: z.string(), severity: z.enum(['error', 'warning']) }),
)

const SmsContent = z.object({ text: z.string(), opt_out_text: z.string(), issues })
const EmailContent = z.object({
  subject: z.string(),
  heading: z.string(),
  paragraphs: z.array(z.string()),
  button_text: z.string(),
  button_url: z.string(),
  opt_out_text: z.string(),
  issues,
})

const Delivery = z.object({
  status: z.enum(['sending', 'paused', 'finishing', 'completed']),
  target: count,
  counts: z.object({
    delivered: count,
    awaiting: count,
    pending: count,
    retry: count,
    skipped: count,
    failed: count,
    unconfirmed: count,
  }),
  reasons: z.array(
    z.object({ status: z.enum(['skipped', 'failed', 'unconfirmed']), reason: z.string(), count }),
  ),
  wait: z
    .object({ reason: z.enum(['rate_limited', 'unavailable', 'auth']), until: instant })
    .nullable(),
  pause: z
    .object({
      by: z.enum(['system', 'user']),
      reason: z.string(),
      affected: count,
      paused_at: instant,
      decide_by: instant,
    })
    .nullable(),
})

const channelBase = {
  enabled: z.boolean(),
  recipients: count,
  blocked: z.array(z.object({ reason: z.string(), count })),
  delivery: Delivery.nullable(),
}

export const Campaign = z.object({
  id: z.string(),
  prompt: z.string(),
  status: CampaignStatus,
  version: z.int(),
  created_at: instant,
  launched_at: instant.nullable(),
  finished_at: instant.nullable(),
  server_time: instant,
  rejection_reason: z.string().nullable(),
  failure: z.object({ stage: z.enum(['rule', 'expansion']), code: z.string() }).nullable(),
  generation: z
    .object({
      id: z.string(),
      kind: z.enum(['rule', 'content', 'audience_revision', 'sms_revision', 'email_revision']),
      status: z.enum(['queued', 'running', 'succeeded', 'failed']),
      run: z.int().positive(),
      error: z.string().nullable(),
    })
    .nullable(),
  audience: z
    .object({
      description: z.string(),
      everyone: z.boolean(),
      unique_recipients: count,
      include_blocked: z.boolean(),
      unsupported: z.array(z.string()),
      unsupported_acknowledged: z.boolean(),
    })
    .nullable(),
  channels: z.array(
    z.discriminatedUnion('channel', [
      z.object({ channel: z.literal('sms'), ...channelBase, content: SmsContent.nullable() }),
      z.object({ channel: z.literal('email'), ...channelBase, content: EmailContent.nullable() }),
    ]),
  ),
})

export const CampaignList = z.array(
  z.object({
    id: z.string(),
    prompt: z.string(),
    status: CampaignStatus,
    created_at: instant,
    channels: z.array(z.object({ channel: Channel, target: count.nullable() })),
    decide_by: instant.nullable(),
  }),
)

export const Meta = z.object({
  mode: z.enum(['test', 'live']),
  model: z.string(),
  example_prompts: z.array(z.object({ title: z.string(), text: z.string() })),
  example_instructions: z.object({
    audience: z.array(z.string()),
    sms: z.array(z.string()),
    email: z.array(z.string()),
  }),
})

export const Draft = z.object({
  run: z.int().positive(),
  field: z.string(),
  delta: z.string(),
  /** Text written before this connection opened. It is shown at once, not typed out. */
  replay: z.boolean(),
})
export const DraftReset = z.object({ run: z.int().positive() })

export type Campaign = z.infer<typeof Campaign>
export type CampaignStatus = z.infer<typeof CampaignStatus>
export type CampaignList = z.infer<typeof CampaignList>
export type Meta = z.infer<typeof Meta>
