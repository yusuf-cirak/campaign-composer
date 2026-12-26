import type { Campaign } from '@/api/schema'
import { type Step, state } from './steps'

type Channel = Campaign['channels'][number]
type Delivery = NonNullable<Channel['delivery']>
type Counts = Delivery['counts']

const SECOND = 1_000
const LONGEST = 240
const DAY = 24 * 60 * 60 * SECOND
export const isoAt = (ms: number) => new Date(ms).toISOString()

/** Changes one channel's delivery. */
export const withDelivery = (
  campaign: Campaign,
  name: Channel['channel'],
  change: (delivery: Delivery) => Delivery,
): Campaign => ({
  ...campaign,
  channels: campaign.channels.map((c) =>
    c.channel === name && c.delivery ? { ...c, delivery: change(c.delivery) } : c,
  ),
})

/** One second of sending. People only move between statuses, so the sum stays the target. */
function advance(name: Channel['channel'], before: Delivery, now: number): Delivery {
  const counts = { ...before.counts }
  const reasons = before.reasons.map((line) => ({ ...line }))
  let { status, wait } = before

  function move(from: keyof Counts, to: keyof Counts, wanted: number, reason?: string) {
    const count = Math.min(wanted, counts[from])
    counts[from] -= count
    counts[to] += count
    if (count === 0 || !reason || (to !== 'skipped' && to !== 'failed')) return
    const line = reasons.find((r) => r.status === to && r.reason === reason)
    if (line) line.count += count
    else reasons.push({ status: to, reason, count })
  }

  const results = Math.ceil(counts.awaiting * (name === 'sms' ? 0.5 : 0.2))
  if (results > 40 && status === 'sending') {
    move('awaiting', 'failed', 1, name === 'sms' ? 'landline' : 'mailbox_not_found')
    if (name === 'sms') move('awaiting', 'retry', 1)
  }
  move('awaiting', 'delivered', results)

  if (wait && Date.parse(wait.until) <= now)
    wait = wait.reason === 'auth' ? { ...wait, until: isoAt(now + 60 * SECOND) } : null
  if (status === 'sending' && !wait) {
    if (counts.pending >= 100) move('pending', 'skipped', 1, 'consent_revoked')
    if (counts.pending > 0) move('pending', 'awaiting', 99)
    else move('retry', 'awaiting', 100)
  }
  if (status === 'finishing') {
    move('pending', 'skipped', 5_000, 'cancelled')
    move('retry', 'skipped', 5_000, 'cancelled')
  }
  const left = counts.pending + counts.retry + (name === 'sms' ? counts.awaiting : 0)
  if ((status === 'sending' || status === 'finishing') && left === 0) status = 'completed'
  return { ...before, status, wait, counts, reasons }
}

/** Every state from now until nothing moves any more, one a second. */
export function send(campaign: Campaign, from: number): Step[] {
  const steps: Step[] = []
  let current = campaign
  for (let second = 1; second <= LONGEST; second++) {
    const now = from + second * SECOND
    const channels = current.channels.map((c) =>
      c.delivery ? { ...c, delivery: advance(c.channel, c.delivery, now) } : c,
    )
    const waiting = channels.some((c) => c.delivery?.status === 'sending' && c.delivery.wait)
    if (!waiting && JSON.stringify(channels) === JSON.stringify(current.channels)) break
    const done = channels.every((c) => !c.delivery || c.delivery.status === 'completed')
    current = {
      ...current,
      channels,
      ...(done && { status: 'completed', finished_at: current.finished_at ?? isoAt(now) }),
    }
    steps.push(state(current, SECOND))
  }
  return steps
}

/** Launched: the recipients are written first, then both channels start (spec §6). */
export function launched(campaign: Campaign, at: number): Step[] {
  const queued: Campaign = { ...campaign, status: 'queued', launched_at: isoAt(at) }
  const sending: Campaign = {
    ...queued,
    status: 'sending',
    channels: campaign.channels.map((c) => ({
      ...c,
      delivery: c.enabled
        ? {
            status: 'sending',
            target: c.recipients,
            counts: {
              delivered: 0,
              awaiting: 0,
              pending: c.recipients,
              retry: 0,
              skipped: 0,
              failed: 0,
              unconfirmed: 0,
            },
            reasons: [],
            wait: null,
            pause: null,
          }
        : null,
    })),
  }
  return [state(queued), state(sending, 2 * SECOND), ...send(sending, at + 2 * SECOND)]
}

export const pausedByUser = (at: number): NonNullable<Delivery['pause']> => ({
  by: 'user',
  reason: 'user',
  affected: 0,
  paused_at: isoAt(at),
  decide_by: isoAt(at + DAY),
})
