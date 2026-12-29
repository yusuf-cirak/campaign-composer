import type { Run, ScenarioMeta, Verdict } from '@/api/scenario'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { formatNumber } from '@/lib/messages'
import { blockTitle, isSendingLane, kindOf, type Lane, lanes, lanesOf, titleOf } from '@/lib/scenario-faults'
import {
  channelNow,
  clock,
  eventText,
  evidence,
  formatSpan,
  isOfFault,
  promiseText,
  resultNames,
  results,
} from '@/lib/scenario-texts'
import { explain, proofLine } from '@/lib/scenario-proof'
import { channelFlow, clockOf, faultSpan, promiseTimer, runLength } from '@/lib/scenario-timeline'
import { cn } from '@/lib/utils'
import { useServerNow } from '@/live/server-clock'
import { Proof, Received } from './promise-proof'
import { ResultMark } from './result-mark'
import { FaultBlock, Flow, Timeline, TimelineRow } from './timeline'

type Props = { meta: ScenarioMeta; run: Run }

/** Seconds since the launch, and at the end the length of the run. */
export function useElapsed(run: Run) {
  const now = useServerNow(!run.ended_at)
  const zero = Date.parse(run.zero_at ?? run.started_at)
  return Math.max(0, ((run.ended_at ? Date.parse(run.ended_at) : now) - zero) / 1000)
}

/** The line, the promises and the events: the same drawing while a run plays and when it is over. */
export function RunBody({ meta, run }: Props) {
  const elapsed = useElapsed(run)
  const isPlaying = !run.ended_at
  const isOfAI = run.faults.some((f) => kindOf(meta, f)?.is_of_ai)
  return (
    <>
      {isPlaying ? <DeadServiceNotes run={run} /> : null}
      <Timeline length={runLength(run, elapsed)} now={isPlaying && run.zero_at ? elapsed : undefined}>
        {lanes.map(({ id, name }) => (
          <TimelineRow key={id} name={name} aside={<LaneNow run={run} lane={id} />}>
            {run.faults.map((fault) => {
              const kind = kindOf(meta, fault)
              if (!kind || !lanesOf(kind, fault.channel).includes(id)) return null
              const { from, to, hasStarted } = faultSpan(run, fault)
              return (
                <FaultBlock
                  key={fault.id}
                  title={blockTitle(meta, fault, id)}
                  from={from}
                  to={to}
                  isPlanned={!hasStarted}
                />
              )
            })}
            {isOfAI && isSendingLane(id) ? (
              <p className="relative z-10 w-fit bg-card text-sm text-muted-foreground">AI koşusunda mesaj gönderilmez.</p>
            ) : id === 'sms' || id === 'email' ? (
              <ChannelNow meta={meta} run={run} channel={id} elapsed={elapsed} />
            ) : null}
          </TimelineRow>
        ))}
      </Timeline>
      <Received run={run} />
      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <Promises meta={meta} run={run} elapsed={elapsed} />
        <Events meta={meta} run={run} />
      </div>
    </>
  )
}

const time = new Intl.DateTimeFormat('tr-TR', { timeStyle: 'medium' })

function DeadServiceNotes({ run }: { run: Run }) {
  const isDown = (name: string) => run.services.some((s) => s.service === name && !(s.is_running && s.is_healthy))
  const notes = [
    isDown('api') &&
      'api kapalı. Bu ekran etkilenmez, çünkü onu ayrı bir servis besler. Kampanyanın kendi sayfası ise "Bağlantı koptu, yeniden bağlanılıyor" yazar ve son bilgileri gösterir.',
    isDown('postgres') &&
      (run.numbers
        ? `Postgres kapalı. Sayılar ${time.format(Date.parse(run.numbers.read_at))} itibarıyla, dönünce güncellenir.`
        : 'Postgres kapalı. Sayılar dönünce görünür.'),
  ].filter((note) => note !== false)
  return notes.map((note) => (
    <Alert key={note} role="status">
      <AlertDescription className="text-foreground">{note}</AlertDescription>
    </Alert>
  ))
}

function LaneNow({ run, lane }: { run: Run; lane: Lane }) {
  if (lane === 'sms' || lane === 'email') {
    const now = run.numbers?.channels.find((c) => c.channel === lane)
    if (!now || now.target === 0) return null
    return <span className="text-sm">%{Math.floor((now.counts.delivered / now.target) * 100)}</span>
  }
  const all = run.services.filter((s) => s.service === lane)
  if (all.length === 0 || run.ended_at) return null
  const up = all.filter((s) => s.is_running && s.is_healthy).length
  const state = lane === 'worker' ? `${up}/${all.length}` : up ? 'Çalışıyor' : all[0]?.is_running ? 'Açılıyor' : 'Kapalı'
  return (
    <span className={cn('text-sm', up === all.length ? 'text-muted-foreground' : 'font-semibold')}>
      {state}
      {lane === 'worker' ? <span className="sr-only"> worker çalışıyor</span> : null}
    </span>
  )
}

type ChannelProps = Props & { channel: 'sms' | 'email'; elapsed: number }
function ChannelNow({ meta, run, channel, elapsed }: ChannelProps) {
  const flow = channelFlow(meta, run, channel, elapsed)
  return (
    <>
      <Flow parts={flow} />
      <ChannelNumbers run={run} channel={channel} isStopped={flow.at(-1)?.isStopped ?? false} />
    </>
  )
}

type NumbersProps = { run: Run; channel: 'sms' | 'email'; isStopped: boolean }
function ChannelNumbers({ run, channel, isStopped }: NumbersProps) {
  const now = run.numbers?.channels.find((c) => c.channel === channel)
  if (!now) return null
  const { delivered, awaiting, pending, retry, skipped, failed, unconfirmed } = now.counts
  const parts = [
    [delivered, 'teslim'],
    [awaiting, 'sonuç bekliyor'],
    [pending, 'gönderilecek'],
    [retry, 'tekrar denenecek'],
    [skipped, 'atlandı'],
    [failed, 'başarısız'],
    [unconfirmed, 'doğrulanamadı'],
  ] as const
  return (
    <p className="relative z-10 w-fit bg-card text-sm text-muted-foreground tabular-nums">
      <span className="font-medium text-foreground">{channelNow(now, isStopped && !run.ended_at)}.</span>{' '}
      {parts
        .filter(([n], i) => i === 0 || n > 0)
        .map(([n, name]) => `${formatNumber(n)} ${name}`)
        .join(', ')}
    </p>
  )
}

function Promises({ meta, run, elapsed }: Props & { elapsed: number }) {
  const rank = ({ result, fault }: Verdict) =>
    (result === '' ? 0 : results.indexOf(result) * 2) + (fault ? 0 : 1)
  const isNotJudged = !!run.ended_at && run.promises.length === 0
  return (
    <section aria-labelledby="promises">
      <h2 id="promises" className="text-lg font-semibold">
        Sözler
      </h2>
      {isNotJudged ? (
        <p className="mt-1 border-t py-2 text-muted-foreground">Koşu bitmeden durduğu için sözler denetlenmedi.</p>
      ) : (
        <ul className="mt-1">
          {run.promises
            .toSorted((a, b) => rank(a) - rank(b))
            .map((verdict) => (
              <PromiseRow
                key={`${verdict.promise} ${verdict.fault ?? ''}`}
                meta={meta}
                run={run}
                verdict={verdict}
                elapsed={elapsed}
              />
            ))}
        </ul>
      )}
    </section>
  )
}

function PromiseRow({ meta, run, verdict, elapsed }: Props & { verdict: Verdict; elapsed: number }) {
  const { promise, result, limit_ms, groups } = verdict
  const fault = run.faults.find((f) => f.id === verdict.fault)
  return (
    <li className="grid grid-cols-[1.25rem_1fr] gap-x-3 border-t py-2">
      <ResultMark result={result || 'open'} className="mt-0.5" />
      <div className="min-w-0">
        <p className="font-medium">
          {promiseText(promise)}
          {fault ? <span className="font-normal text-muted-foreground"> ({titleOf(meta, fault)})</span> : null}
        </p>
        <p className="max-w-prose text-sm text-muted-foreground">{explain(promise)}</p>
        {result ? (
          <p className="mt-1 text-sm">
            <b className="font-semibold">{resultNames[result]}.</b> {evidence(verdict)}
          </p>
        ) : (
          <PromiseProgress timer={limit_ms ? promiseTimer(run, verdict, elapsed) : null} limit={(limit_ms ?? 0) / 1000} />
        )}
        <Proof groups={groups} meta={meta} run={run} />
      </div>
    </li>
  )
}

type Timer = NonNullable<ReturnType<typeof promiseTimer>>
function PromiseProgress({ timer, limit }: { timer: Timer | null; limit: number }) {
  if (!timer) return <p className="text-sm text-muted-foreground">Koşu sonunda denetlenir</p>
  const spent = `${formatSpan(timer.spent * 1000)}, sınır ${formatSpan(limit * 1000)}`
  return (
    <>
      <p className="text-sm text-muted-foreground">
        {timer.isOver ? `Oldu: ${spent}. Koşu sonunda denetlenir` : `Bekleniyor: ${spent}`}
      </p>
      <div aria-hidden="true" className="mt-1 h-2 max-w-80 overflow-hidden rounded-xs border border-foreground bg-background">
        <div
          className={cn('h-full origin-left', timer.spent > limit ? 'bg-destructive' : 'bg-foreground')}
          style={{ transform: `scaleX(${Math.min(1, timer.spent / limit)})` }}
        />
      </div>
    </>
  )
}

function Events({ meta, run }: Props) {
  const at = clockOf(run)
  const titleOfFault = (id: string) => {
    const fault = run.faults.find((f) => f.id === id)
    return fault ? titleOf(meta, fault) : 'Arıza'
  }
  const lines = run.events.flatMap((event) => {
    const text = eventText(event, titleOfFault)
    if (!text) return []
    const seconds = at(event.at)
    const line = { key: `${event.at} ${text}`, seconds, text, isStrong: isOfFault(event), details: [] as string[] }
    if (event.kind === 'promises_checked')
      line.details = run.promises.map((v) => {
        const proof = proofLine(v)
        return `${promiseText(v.promise)}: ${v.result ? resultNames[v.result].toLocaleLowerCase('tr') : ''}${proof ? `. ${proof}` : ''}`
      })
    return [line]
  })
  // Several faults may end with the same message.
  const once = [...new Map(lines.map((line) => [line.key, line])).values()]
  return (
    <section aria-labelledby="events">
      <h2 id="events" className="text-lg font-semibold">
        Olaylar
      </h2>
      <ol reversed className="mt-1 text-sm">
        {once.toSorted((a, b) => b.seconds - a.seconds).map(({ key, seconds, text, isStrong, details }) => (
          <li key={key} className="grid grid-cols-[2.75rem_1fr] gap-2 border-t py-1.5">
            <span className="text-muted-foreground tabular-nums">{clock(seconds)}</span>
            <div className={cn(isStrong && 'font-semibold')}>
              {text}
              {details.length > 0 ? (
                <ul className="mt-1 grid gap-1 text-muted-foreground">
                  {details.map((detail, i) => (
                    <li key={i}>{detail}</li>
                  ))}
                </ul>
              ) : null}
            </div>
          </li>
        ))}
      </ol>
    </section>
  )
}
