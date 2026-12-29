import { queryOptions } from '@tanstack/react-query'
import * as z from 'zod'
import { get } from './client'
import { Channel } from './schema'

// Mirrors docs/spec.md §14. Kinds, promises and reasons stay open strings: a name that this screen
// does not know must not hide the whole run.
const instant = z.iso.datetime({ offset: true })
const count = z.int().nonnegative()

export const Fault = z.object({
  id: z.string(),
  kind: z.string(),
  channel: Channel.optional(),
  /** Seconds after the launch. */
  at: count,
  seconds: count.optional(),
  /** How many workers die. */
  count: count.optional(),
  /** Where in its work the worker dies that serves the channel. */
  moment: z.string().optional(),
})

export const ScenarioMeta = z.object({
  is_docker_available: z.boolean(),
  /** Why no run can start now. */
  blocker: z.string().optional(),
  grafana_port: count,
  promises: z.array(z.string()),
  ai_promises: z.array(z.string()),
  faults: z.array(
    z.object({
      kind: z.string(),
      title: z.string(),
      channels: z.array(Channel),
      durations: z.array(count),
      promises: z.array(z.string()),
      is_death: z.boolean(),
      is_of_ai: z.boolean(),
      is_blocking: z.boolean(),
    }),
  ),
  moments: z.array(z.string()),
  workers: count,
  presets: z.array(z.object({ id: z.string(), seconds: count, faults: z.array(Fault) })),
})

const Result = z.enum(['kept', 'known_limit', 'untested', 'broken'])

const summary = {
  id: z.string(),
  preset: z.string(),
  status: z.enum(['running', 'finished', 'stopped']),
  series_id: z.string().optional(),
  reason: z.string().optional(),
  result: Result.optional(),
  started_at: instant,
  ended_at: instant.nullable(),
}
export const RunSummary = z.object(summary)

const Step = z.object({ at: instant, kind: z.string(), detail: z.string().optional(), code: z.string().optional() })

/** A person, request, channel or number. A person is only a delivery id. */
const Item = z.object({
  delivery: z.string().optional(),
  batch: z.string().optional(),
  channel: Channel.optional(),
  status: z.string().optional(),
  reason: z.string().optional(),
  name: z.string().optional(),
  values: z.array(z.int()).optional(),
  took_ms: z.int().optional(),
  steps: z.array(Step).optional(),
})

const Group = z.object({
  name: z.string(),
  /** What the group means for the promise; empty when it is only told. */
  result: z.string(),
  count,
  /** The first ones only. */
  items: z.array(Item),
})

export const Verdict = z.object({
  promise: z.string(),
  fault: z.string().optional(),
  /** Empty until the run is over. */
  result: Result.or(z.literal('')),
  reason: z.string().optional(),
  checked: count,
  broken: count,
  undecided: count,
  known: count,
  took_ms: count.optional(),
  limit_ms: count.optional(),
  planned_ms: count.optional(),
  is_leader_dead: z.boolean().optional(),
  /** Where everything ended that was looked at. The numbers above are added up from them. */
  groups: z.array(Group),
})

export const Run = z.object({
  ...summary,
  server_time: instant,
  zero_at: instant.nullable(),
  waiting_for: z.string().optional(),
  campaign_id: z.string().nullable(),
  numbers: z
    .object({
      read_at: instant,
      channels: z.array(
        z.object({
          channel: Channel,
          status: z.enum(['sending', 'cancelling', 'cancelled', 'completed']),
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
          wait: z.object({ reason: z.string(), until: instant }).nullable(),
          cancel_reason: z.string().nullable(),
        }),
      ),
    })
    .nullable(),
  faults: z.array(Fault),
  services: z.array(
    z.object({
      service: z.string(),
      id: z.string(),
      is_running: z.boolean(),
      is_healthy: z.boolean(),
      started_at: instant.nullable(),
      died_at: instant.nullable(),
    }),
  ),
  events: z.array(
    z.object({
      at: instant,
      source: z.string(),
      kind: z.string(),
      channel: Channel.optional(),
      service: z.string().optional(),
      fault: z.string().optional(),
      reason: z.string().optional(),
      until: instant.optional(),
      container: z.string().optional(),
      job: count.optional(),
    }),
  ),
  promises: z.array(Verdict),
  /** People by the number of messages that reached them: 0, 1, 2, 3, more. Empty before the judgement. */
  received: z.array(z.object({ channel: Channel, people: z.array(count).length(5) })),
})

/** All presets, one after the other. It lives at the same addresses as a run. */
export const Series = z.object({
  ...summary,
  server_time: instant,
  waiting_for: z.string().optional(),
  total: count,
  runs: z.array(RunSummary),
  current: Run.nullable(),
})

export const RunOrSeries = z.union([Run, Series])

export const RunList = z.array(
  z.object({ ...summary, total: count.optional(), runs: z.array(RunSummary).optional() }),
)

export type Fault = z.infer<typeof Fault>
export type ScenarioMeta = z.infer<typeof ScenarioMeta>
export type FaultKind = ScenarioMeta['faults'][number]
export type Result = z.infer<typeof Result>
export type RunSummary = z.infer<typeof RunSummary>
export type Verdict = z.infer<typeof Verdict>
export type Run = z.infer<typeof Run>
export type RunEvent = Run['events'][number]
export type Series = z.infer<typeof Series>
export type RunOrSeries = z.infer<typeof RunOrSeries>
export type RunList = z.infer<typeof RunList>

export const isSeries = (run: RunOrSeries): run is Series => 'current' in run

export const runsPath = '/api/scenario/runs'
export const runPath = (id: string) => `${runsPath}/${encodeURIComponent(id)}`

export const scenarioMetaQuery = queryOptions({
  queryKey: ['scenario', 'meta'],
  queryFn: ({ signal }) => get(ScenarioMeta, '/api/scenario/meta', signal),
})

export const runListQuery = queryOptions({
  queryKey: ['scenario', 'runs'],
  queryFn: ({ signal }) => get(RunList, runsPath, signal),
})

/** The live connection keeps this entry fresh, as it does for a campaign (D52). */
export const runQuery = (id: string) =>
  queryOptions({
    queryKey: ['scenario', 'run', id],
    queryFn: ({ signal }) => get(RunOrSeries, runPath(id), signal),
    staleTime: Infinity,
  })
