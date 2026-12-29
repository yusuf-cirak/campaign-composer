import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { type RunList, runListQuery, type RunSummary, type ScenarioMeta } from '@/api/scenario'
import { Button } from '@/components/ui/button'
import { formatDate } from '@/lib/messages'
import { kindOf, presetName } from '@/lib/scenario-faults'
import { countResults, formatSpan, summaryResult } from '@/lib/scenario-texts'
import { ResultMark } from './result-mark'
import { formatMinutes } from './series-view'
import type { Wish } from './use-start-run'

type Props = { meta: ScenarioMeta; start: { isPending: boolean; mutate: (wish: Wish) => void } }

export function RunHistory({ meta, start }: Props) {
  const { data: runs, isError } = useQuery(runListQuery)
  const seconds = meta.presets.reduce((sum, preset) => sum + preset.seconds, 0)
  const deaths = meta.presets.filter((p) => p.faults.some((f) => kindOf(meta, f)?.is_death)).length
  return (
    <section aria-labelledby="runs">
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <h2 id="runs" className="text-lg font-semibold">
          Geçmiş koşular
        </h2>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <p id="run-all" className="text-sm text-muted-foreground">
            {meta.presets.length} hazır senaryo sırayla, yaklaşık {formatMinutes(seconds)}.
            {meta.is_docker_available ? null : ` Docker'a erişim olmadığı için ${deaths} tanesi denenmez.`}
          </p>
          <Button
            variant="outline"
            aria-describedby="run-all"
            disabled={start.isPending || meta.blocker === 'run_active'}
            onClick={() => start.mutate({ preset: 'all' })}
          >
            Hepsini çalıştır
          </Button>
        </div>
      </div>
      {isError && !runs ? (
        <p className="mt-2 border-t py-3 text-muted-foreground">Geçmiş koşular okunamadı.</p>
      ) : runs?.length === 0 ? (
        <p className="mt-2 border-t py-3 text-muted-foreground">Henüz koşu yok. Biten koşular burada durur.</p>
      ) : runs ? (
        <RunRows runs={runs} />
      ) : null}
    </section>
  )
}

export function RunRows({ runs }: { runs: RunSummary[] | RunList }) {
  return (
    <ul className="mt-2">
      {runs.map((run) => (
        <li
          key={run.id}
          className="relative grid grid-cols-[1.25rem_1fr_auto] items-center gap-x-3 gap-y-0.5 border-t py-2.5 hover:bg-card md:grid-cols-[1.25rem_16rem_1fr_7rem_8.5rem]"
        >
          <ResultMark result={run.result ?? 'open'} />
          <Link
            to="/scenario"
            search={{ run: run.id }}
            className="after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-ring"
          >
            {presetName(run.preset)}
          </Link>
          <span className="text-sm text-muted-foreground max-md:col-span-2 max-md:col-start-2 max-md:row-start-2">
            {summaryResult(run)}
            {'runs' in run && run.runs ? ` (${countResults(run.runs) || `${run.runs.length} koşu`})` : null}
          </span>
          <span className="text-sm text-muted-foreground max-md:hidden">
            {run.ended_at ? formatSpan(Date.parse(run.ended_at) - Date.parse(run.started_at)) : null}
          </span>
          <time dateTime={run.started_at} className="text-sm text-muted-foreground max-md:col-start-3 max-md:row-start-1">
            {formatDate(run.started_at)}
          </time>
        </li>
      ))}
    </ul>
  )
}
