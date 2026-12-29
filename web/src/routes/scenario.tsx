import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { useState } from 'react'
import * as z from 'zod'
import { ApiError } from '@/api/client'
import {
  isSeries,
  runListQuery,
  RunOrSeries,
  runPath,
  runQuery,
  type ScenarioMeta,
  scenarioMetaQuery,
} from '@/api/scenario'
import { ConnectionNotice } from '@/components/connection-notice'
import { PageMessage } from '@/components/page-message'
import { RunHistory } from '@/components/scenario/run-history'
import { RunView } from '@/components/scenario/run-view'
import { SeriesView } from '@/components/scenario/series-view'
import { firstDraft, Setup } from '@/components/scenario/setup'
import { useStartRun } from '@/components/scenario/use-start-run'
import { buttonVariants } from '@/components/ui/button'
import { ServerClock } from '@/live/server-clock'
import { useLiveState } from '@/live/use-live-state'

export const Route = createFileRoute('/scenario')({
  validateSearch: z.object({ run: z.string().optional().catch(undefined) }),
  loaderDeps: ({ search }) => ({ run: search.run }),
  loader: async ({ context: { queryClient }, deps: { run } }) => {
    try {
      await Promise.all([
        queryClient.query({ ...scenarioMetaQuery, staleTime: 'static' }),
        run
          ? queryClient.query({ ...runQuery(run), staleTime: 'static' })
          : queryClient.query({ ...runListQuery, staleTime: 'static' }),
      ])
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) throw notFound()
      throw error
    }
  },
  component: ScenarioPage,
  notFoundComponent: RunNotFound,
})

function RunNotFound() {
  return (
    <PageMessage title="Koşu bulunamadı" description="Bu koşu yok veya eski olduğu için silinmiş.">
      <Link to="/scenario" className={buttonVariants()}>
        Senaryo moduna dön
      </Link>
    </PageMessage>
  )
}

const page = 'mx-auto grid w-full max-w-310 content-start gap-5 px-4 py-4 pb-10 sm:px-5'
/** What blocks a run ends without telling this screen. */
const META_EVERY = 5_000

function ScenarioPage() {
  const { run } = Route.useSearch()
  const { data: meta } = useSuspenseQuery({ ...scenarioMetaQuery, refetchInterval: META_EVERY })
  // It outlives a run, so the same scenario can be changed a little and run again.
  const [draft, setDraft] = useState(() => firstDraft(meta))
  const start = useStartRun()
  if (run) return <RunPage key={run} id={run} meta={meta} start={start} />
  return (
    <div className={page}>
      <Setup meta={meta} draft={draft} onDraft={setDraft} start={start} />
      <RunHistory meta={meta} start={start} />
    </div>
  )
}

type RunPageProps = { id: string; meta: ScenarioMeta; start: ReturnType<typeof useStartRun> }
function RunPage({ id, meta, start }: RunPageProps) {
  // The failed background read is reported by the notice; the last good data stays on screen.
  const { data: run, dataUpdatedAt } = useQuery({ ...runQuery(id), throwOnError: false })
  const live = useLiveState({
    path: runPath(id),
    queryKey: runQuery(id).queryKey,
    schema: RunOrSeries,
    isFinal: ({ status }) => status !== 'running',
  })
  if (live.status === 'gone') return <RunNotFound />
  if (!run) return null
  const isPlaying = run.status === 'running'
  return (
    <ServerClock value={Date.parse(run.server_time) - dataUpdatedAt}>
      <ConnectionNotice
        lost={live.status === 'lost'}
        contractBroken={live.contractBroken}
        updatedAt={dataUpdatedAt}
        sending={isPlaying}
      />
      <div className={page}>
        {isSeries(run) ? <SeriesView meta={meta} series={run} /> : <RunView meta={meta} run={run} />}
        {isPlaying ? null : <RunHistory meta={meta} start={start} />}
      </div>
    </ServerClock>
  )
}
