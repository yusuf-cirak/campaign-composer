import * as z from 'zod'
import type { Campaign } from '@/api/schema'
import { missingTexts } from '@/lib/preparation'
import { audience, emailContent, generation, meta, smsContent } from './fixtures'
import { launched, pausedByUser, send, withDelivery } from './sending'
import { type Step, state, write, writeEmail, writeSms } from './steps'

/** What the pretend server understands. Each change also carries the campaign's version. */
export const Change = z.discriminatedUnion('name', [
  z.object({ name: z.literal('content'), channel: z.string(), content: z.record(z.string(), z.unknown()) }),
  z.object({ name: z.literal('channels'), channels: z.array(z.string()) }),
  z.object({ name: z.literal('audience'), include_blocked: z.boolean() }),
  z.object({ name: z.literal('revise'), part: z.enum(['audience', 'sms', 'email']), instruction: z.string() }),
  z.object({ name: z.literal('generate') }),
  z.object({ name: z.literal('launch') }),
  z.object({ name: z.literal('pause'), channel: z.enum(['sms', 'email']) }),
  z.object({
    name: z.enum(['resume', 'finish']),
    channel: z.enum(['sms', 'email']),
    paused_at: z.string(),
  }),
])
export type Change = z.infer<typeof Change>

/** Whether the channel is in the state this request is about, as the server's UPDATE checks it. */
export function applies(now: Campaign, change: Change): boolean {
  if (change.name !== 'pause' && change.name !== 'resume' && change.name !== 'finish') return true
  const delivery = now.channels.find((c) => c.channel === change.channel)?.delivery
  if (change.name === 'pause') return delivery?.status === 'sending'
  return delivery?.status === 'paused' && delivery.pause?.paused_at === change.paused_at
}

export const isExample = (part: 'audience' | 'sms' | 'email', instruction: string) =>
  meta.example_instructions[part].includes(instruction.trim())

/** The server's own rule check, reduced to the length limits. */
function checked(channel: Campaign['channels'][number]): Campaign['channels'][number] {
  const issue = (field: string) => [{ field, code: 'too_long', severity: 'error' as const }]
  if (channel.channel === 'sms') {
    if (!channel.content) return channel
    const { text, opt_out_text } = channel.content
    const issues = [...text, ...opt_out_text].length > 160 ? issue('text') : []
    return { ...channel, content: { ...channel.content, issues } }
  }
  if (!channel.content) return channel
  const issues = [...channel.content.subject].length > 80 ? issue('subject') : []
  return { ...channel, content: { ...channel.content, issues } }
}

/** Keeps the fixtures' overlap between the two channels: 3.000 + 5.000 messages, 6.200 people. */
function countPeople(campaign: Campaign): Campaign {
  const counts = campaign.channels.filter((c) => c.enabled && c.recipients > 0).map((c) => c.recipients)
  const sum = counts.reduce((total, n) => total + n, 0)
  const unique_recipients = counts.length > 1 ? Math.round(sum * 0.775) : sum
  return { ...campaign, audience: { ...(campaign.audience ?? audience), unique_recipients } }
}

const shortSms = 'Sepetin seni bekliyor, %15 indirimle tamamla: magaza.example/sepet'
const newSubject = 'Sepetinde unuttuğun bir şey var, üstelik %15 indirimli'

/** What a change sets in motion, starting from the campaign as it is now. */
export function respond(now: Campaign, change: Change, at: number): Step[] {
  const next = { ...now, version: now.version + 1 }
  switch (change.name) {
    case 'content':
      return [
        state({
          ...next,
          channels: now.channels.map((c) =>
            c.channel === change.channel && c.content
              ? checked({ ...c, content: { ...c.content, ...change.content } } as typeof c)
              : c,
          ),
        }),
      ]
    case 'channels':
      return [
        state(
          countPeople({
            ...next,
            channels: now.channels.map((c) => ({ ...c, enabled: change.channels.includes(c.channel) })),
          }),
        ),
      ]
    case 'audience': {
      if (now.audience?.include_blocked === change.include_blocked) return [state(next)]
      const sign = change.include_blocked ? 1 : -1
      const channels = now.channels.map((c) => ({
        ...c,
        recipients: c.recipients + sign * c.blocked.reduce((sum, b) => sum + b.count, 0),
      }))
      const counted = countPeople({ ...next, channels })
      return [
        state({
          ...counted,
          audience: { ...(counted.audience ?? audience), include_blocked: change.include_blocked },
        }),
      ]
    }
    case 'generate': {
      const missing = missingTexts(now).map((c) => c.channel)
      const running = { ...now, generation: generation('content', { status: 'running' }) }
      return [
        state(running),
        { do: 'reset', run: 1, wait: 600 },
        ...(missing.includes('sms') ? writeSms(1) : []),
        ...(missing.includes('email') ? writeEmail(1) : []),
        state(
          {
            ...next,
            generation: generation('content'),
            channels: now.channels.map((c) => {
              if (!missing.includes(c.channel)) return c
              return c.channel === 'sms'
                ? { ...c, content: smsContent }
                : { ...c, content: emailContent }
            }),
          },
          300,
        ),
      ]
    }
    case 'revise':
      return revise(now, next, change.part)
    case 'launch':
      return launched(next, at)
    case 'pause':
    case 'resume':
    case 'finish': {
      const status = { pause: 'paused', resume: 'sending', finish: 'finishing' } as const
      const changed = withDelivery(now, change.channel, (delivery) => ({
        ...delivery,
        status: status[change.name],
        pause: change.name === 'pause' ? pausedByUser(at) : null,
      }))
      return [state(changed), ...send(changed, at)]
    }
  }
}

function revise(now: Campaign, next: Campaign, part: 'audience' | 'sms' | 'email'): Step[] {
  const kind = `${part}_revision` as const
  const running = state({ ...now, generation: generation(kind, { status: 'running' }) })
  if (part === 'audience') {
    const narrowed = countPeople({
      ...next,
      channels: now.channels.map((c) => ({ ...c, recipients: Math.round(c.recipients / 2) })),
    })
    const description = `${audience.description} Yalnızca kadın müşteriler.`
    return [
      running,
      state(
        {
          ...narrowed,
          generation: generation(kind),
          audience: {
            ...(narrowed.audience ?? audience),
            description,
            unsupported_acknowledged: false,
          },
        },
        1_500,
      ),
    ]
  }
  const draft =
    part === 'sms' ? write(1, 'sms.text', shortSms) : writeEmail(1, { ...emailContent, subject: newSubject })
  return [
    running,
    { do: 'reset', run: 1, wait: 600 },
    ...draft,
    state(
      {
        ...next,
        generation: generation(kind),
        channels: now.channels.map((c) => {
          if (c.channel !== part || !c.content) return c
          return c.channel === 'sms'
            ? { ...c, content: { ...c.content, text: shortSms, issues: [] } }
            : { ...c, content: { ...c.content, subject: newSubject, issues: [] } }
        }),
      },
      300,
    ),
  ]
}
