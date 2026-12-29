import type { ScenarioMeta, Series } from '@/api/scenario'
import { Link } from '@tanstack/react-router'
import { buttonVariants } from '@/components/ui/button'
import { presetName } from '@/lib/scenario-faults'
import { blockerTexts, countResults, formatSpan, resultNames } from '@/lib/scenario-texts'
import { useServerNow } from '@/live/server-clock'
import { useHeadingFocus } from './heading-focus'
import { ResultMark } from './result-mark'
import { RunBody } from './run-body'
import { RunRows } from './run-history'
import { StopButton } from './run-view'

export function SeriesView({ meta, series }: { meta: ScenarioMeta; series: Series }) {
  const heading = useHeadingFocus(series.status)
  const isPlaying = series.status === 'running'
  const { current } = series
  const over = series.runs.filter((run) => run.status !== 'running')
  const title = isPlaying
    ? `Hepsi çalışıyor: ${Math.min(over.length + 1, series.total)} / ${series.total}`
    : `${over.length} koşu: ${countResults(over) || 'sonuç yok'}`
  return (
    <>
      <title>{`${title} | Senaryo modu`}</title>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        {isPlaying ? null : <ResultMark result={series.result ?? 'open'} className="size-9" />}
        <div>
          <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold text-balance outline-none">
            {title}
          </h1>
          <p className="text-muted-foreground">
            {isPlaying ? (
              <TimeLeft meta={meta} series={series} />
            ) : (
              `${series.status === 'stopped' ? 'Durduruldu' : 'Bitti'}, genel sonuç: ${series.result ? resultNames[series.result] : 'yok'}`
            )}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3 sm:ml-auto">
          {isPlaying ? (
            <StopButton id={series.id} />
          ) : (
            <Link to="/scenario" className={buttonVariants()}>
              Yeni koşu
            </Link>
          )}
        </div>
      </div>
      {isPlaying && !current && series.waiting_for ? (
        <p role="status">{blockerTexts[series.waiting_for]?.title ?? 'Bekleniyor'}. Bitince sıradaki koşu başlar.</p>
      ) : null}
      {current ? (
        <>
          <h2 className="text-lg font-semibold">Süren koşu: {presetName(current.preset)}</h2>
          <RunBody meta={meta} run={current} />
        </>
      ) : null}
      {over.length > 0 ? (
        <section aria-labelledby="series-runs">
          <h2 id="series-runs" className="text-lg font-semibold">
            Biten koşular
          </h2>
          <RunRows runs={over} />
        </section>
      ) : null}
    </>
  )
}

function TimeLeft({ meta, series: { runs, current } }: { meta: ScenarioMeta; series: Series }) {
  const now = useServerNow()
  const left = meta.presets
    .filter(({ id }) => !runs.some((run) => run.preset === id && run.status !== 'running'))
    .map(({ id, seconds }) =>
      current?.preset === id ? Math.max(0, seconds - (now - Date.parse(current.started_at)) / 1000) : seconds,
    )
    .reduce((sum, seconds) => sum + seconds, 0)
  return <>Yaklaşık {formatMinutes(left)} kaldı</>
}

/** An estimate does not pretend to know the seconds. */
export const formatMinutes = (seconds: number) => formatSpan(Math.max(1, Math.ceil(seconds / 60)) * 60_000)
