import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ExternalLinkIcon } from 'lucide-react'
import { post } from '@/api/client'
import { type Run, runPath, RunOrSeries, type ScenarioMeta } from '@/api/scenario'
import { Alert, AlertTitle } from '@/components/ui/alert'
import { Button, buttonVariants } from '@/components/ui/button'
import { presetName } from '@/lib/scenario-faults'
import { clock, endReason, formatSpan, headline, startError, waitingTexts } from '@/lib/scenario-texts'
import { useHeadingFocus } from './heading-focus'
import { ResultMark } from './result-mark'
import { RunBody, useElapsed } from './run-body'

const link = 'inline-flex min-h-11 items-center gap-1 underline underline-offset-4'

export function RunView({ meta, run }: { meta: ScenarioMeta; run: Run }) {
  const heading = useHeadingFocus(run.status)
  const isPlaying = run.status === 'running'
  const title = isPlaying ? presetName(run.preset) : headline(run)
  return (
    <>
      <title>{`${title} | Senaryo modu`}</title>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        {isPlaying ? null : <ResultMark result={run.result ?? 'open'} className="size-9" />}
        <div>
          <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold text-balance outline-none">
            {title}
          </h1>
          {isPlaying ? <Playing run={run} /> : <Ended run={run} />}
        </div>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-1 sm:ml-auto">
          {isPlaying ? <StopButton id={run.id} /> : <ResultLinks meta={meta} run={run} />}
        </div>
      </div>
      <RunBody meta={meta} run={run} />
    </>
  )
}

function Playing({ run }: { run: Run }) {
  const elapsed = useElapsed(run)
  return (
    <p className="text-muted-foreground tabular-nums">
      <span role="status">{waitingTexts[run.waiting_for ?? ''] ?? 'Koşu sürüyor'}</span>
      {run.zero_at ? `, ${clock(elapsed)} geçti. Koşu son arızadan en geç 8 dakika sonra biter.` : null}
    </p>
  )
}

function Ended({ run }: { run: Run }) {
  const took = run.ended_at ? Date.parse(run.ended_at) - Date.parse(run.started_at) : 0
  return (
    <p className="text-muted-foreground">
      {presetName(run.preset)}, {formatSpan(took)} sürdü. {endReason(run.reason)}
    </p>
  )
}

export function StopButton({ id }: { id: string }) {
  const stop = useMutation({ mutationFn: () => post(RunOrSeries, `${runPath(id)}/stop`, {}) })
  return (
    <>
      <Button variant="outline" disabled={stop.isPending || stop.isSuccess} onClick={() => stop.mutate()}>
        {stop.isPending || stop.isSuccess ? 'Durduruluyor…' : 'Durdur'}
      </Button>
      {stop.error ? (
        <Alert variant="destructive" className="basis-full">
          <AlertTitle>{startError(stop.error)}</AlertTitle>
        </Alert>
      ) : null}
    </>
  )
}

function ResultLinks({ meta, run }: { meta: ScenarioMeta; run: Run }) {
  return (
    <>
      {run.series_id ? (
        <Link to="/scenario" search={{ run: run.series_id }} className={link}>
          Bütün koşular
        </Link>
      ) : null}
      {run.campaign_id ? (
        <Link to="/campaigns/$id" params={{ id: run.campaign_id }} className={link}>
          Kampanyayı aç
        </Link>
      ) : null}
      {meta.grafana_port ? (
        <a href={grafanaLink(meta.grafana_port, run)} target="_blank" rel="noreferrer" className={link}>
          Grafana'da aç
          <ExternalLinkIcon aria-label="yeni sekmede" className="size-4" />
        </a>
      ) : null}
      <Link to="/scenario" className={buttonVariants()}>
        Yeni koşu
      </Link>
    </>
  )
}

/** The system page from a minute before the run to a minute after it. */
function grafanaLink(port: number, run: Run) {
  const minute = 60_000
  const from = Date.parse(run.started_at) - minute
  const to = Date.parse(run.ended_at ?? run.server_time) + minute
  return `http://${location.hostname}:${port}/d/scc-system?from=${from}&to=${to}`
}
