import type { Fault, Run, RunEvent, ScenarioMeta } from '@/api/scenario'
import { kindOf } from './scenario-faults'

/** Seconds after the launch. */
export type Span = { from: number; to: number }

const SETUP_LEAST = 120
const RUN_LEAST = 60

const lastEnd = (faults: Fault[]) => Math.max(0, ...faults.map((f) => f.at + (f.seconds ?? 0)))
const roundUp = (seconds: number, step: number) => Math.ceil(seconds / step) * step

export const setupLength = (faults: Fault[]) => Math.max(SETUP_LEAST, roundUp(lastEnd(faults) + 60, 60))

/** The line grows in steps, so the blocks do not creep with every second. */
export function runLength(run: Run, now: number): number {
  if (run.ended_at) return Math.max(RUN_LEAST, now)
  return Math.max(SETUP_LEAST, roundUp(Math.max(lastEnd(run.faults) + 30, now + 5), 60))
}

export const timeSteps = (length: number) => (length > 480 ? 120 : length > 180 ? 60 : 30)

const serviceOf = (fault: Fault) =>
  fault.kind.endsWith('_death') ? (fault.kind === 'ai_worker_death' ? 'worker' : fault.kind.replace('_death', '')) : null

type Clock = (iso: string) => number
export const clockOf = (run: Run): Clock => {
  const zero = Date.parse(run.zero_at ?? run.started_at)
  return (iso) => (Date.parse(iso) - zero) / 1000
}

/** The runner answers in whole seconds, so a death may be noted a little before its own fault. */
const SLACK = 1

function begins(run: Run, fault: Fault, at: Clock): number | null {
  const service = serviceOf(fault)
  const event = run.events.find((e) =>
    service
      ? e.kind === 'service_died' && e.service === service && at(e.at) >= fault.at - SLACK
      : e.kind === 'fault_started' && e.fault === fault.id,
  )
  return event ? at(event.at) : null
}

/** Where a fault really was. Until it starts, and when nothing tells, where it is planned. */
export function faultSpan(run: Run, fault: Fault): Span & { hasStarted: boolean } {
  const at = clockOf(run)
  const start = begins(run, fault, at)
  const from = start ?? fault.at
  const ended = run.events.find((e) => e.kind === 'fault_ended' && e.fault === fault.id)
  return { from, to: ended ? at(ended.at) : from + (fault.seconds ?? 0), hasStarted: start !== null }
}

type SendingChannel = 'sms' | 'email'
const firstOf = (events: RunEvent[], channel: SendingChannel, ...kinds: string[]) =>
  events.find((e) => e.channel === channel && kinds.includes(e.kind))

/** When the channel was sending and when it stood still, up to `now`. */
export function channelFlow(meta: ScenarioMeta, run: Run, channel: SendingChannel, now: number) {
  const launched = run.events.find((e) => e.kind === 'launched')
  if (!launched || !run.zero_at) return []
  const at = clockOf(run)
  const start = Math.max(0, at(launched.at))
  const last = firstOf(run.events, channel, 'channel_ended', 'channel_cancelled')
  const end = Math.max(start, Math.min(now, last ? at(last.at) : now))

  const stops: Span[] = []
  for (const e of run.events)
    if (e.kind === 'channel_waits' && e.channel === channel && e.until)
      stops.push({ from: at(e.at), to: at(e.until) })
  for (const fault of run.faults) {
    if (!kindOf(meta, fault)?.is_blocking || (fault.channel && fault.channel !== channel)) continue
    const effect = run.events.find((e) => e.kind === 'first_effect' && e.fault === fault.id)
    const from = effect ? at(effect.at) : serviceOf(fault) ? begins(run, fault, at) : null
    if (from === null) continue
    const resumed = run.events.find(
      (e) => e.kind === 'resumed' && e.fault === fault.id && e.channel === channel,
    )
    stops.push({ from, to: resumed ? at(resumed.at) : end })
  }

  const flow: (Span & { isStopped: boolean })[] = []
  let cursor = start
  // The provider's limit holds a channel for parts of a second all the time. That is sending, too.
  const long = stops.filter(({ from, to }) => to - from >= 1).sort((a, b) => a.from - b.from)
  for (const stop of long) {
    const from = Math.max(cursor, Math.min(end, stop.from))
    const to = Math.min(end, stop.to)
    if (to <= from) continue
    if (from > cursor) flow.push({ from: cursor, to: from, isStopped: false })
    const before = flow.at(-1)
    if (before?.isStopped && before.to === from) before.to = to
    else flow.push({ from, to, isStopped: true })
    cursor = to
  }
  if (end > cursor) flow.push({ from: cursor, to: end, isStopped: false })
  return flow
}

/** How far a promise about time is: it counts from the end of the last thing that stops the sending. */
export function promiseTimer(run: Run, { promise, fault: id }: { promise: string; fault?: string }, now: number) {
  const fault = run.faults.find((f) => f.id === id)
  if (!fault) return null
  const at = clockOf(run)
  const events = (kind: string) => run.events.filter((e) => e.kind === kind && e.fault === id)
  if (promise === 'error_shown') {
    const start = events('fault_started')[0]
    const shown = run.events.find((e) => e.kind === 'ai_failed')
    if (!start) return null
    return { spent: (shown ? at(shown.at) : now) - at(start.at), isOver: !!shown }
  }
  if (promise !== 'resumes' && promise !== 'goes_on') return null
  const over = run.faults.map((f) => {
    const span = faultSpan(run, f)
    // A worker that dies is replaced by the others; the rest has to come back first.
    return f.kind === 'worker_death' && (f.count ?? 1) < 3 ? span.from : span.to
  })
  const from = Math.max(...over)
  const channels = (['sms', 'email'] as const).filter((c) => !fault.channel || fault.channel === c)
  const isEnded = (c: SendingChannel) => !!firstOf(run.events, c, 'channel_ended', 'channel_cancelled')
  const resumed = channels.map((c) => events('resumed').find((e) => e.channel === c))
  const isOver = channels.every((c, i) => resumed[i] || isEnded(c))
  if (now < from) return null
  const until = isOver ? Math.max(from, ...resumed.map((e) => (e ? at(e.at) : from))) : now
  return { spent: until - from, isOver }
}
