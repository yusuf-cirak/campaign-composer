import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { post } from '@/api/client'
import { type Fault, runQuery, RunOrSeries, runsPath, scenarioMetaQuery } from '@/api/scenario'
import { useIntentKey } from '@/lib/intent-key'

export type Wish = { preset: string } | { faults: Fault[] }

/** The screen names the run, so a request that is sent again cannot start a second one. */
export function useStartRun() {
  const client = useQueryClient()
  const navigate = useNavigate()
  const once = useIntentKey()
  return useMutation({
    mutationFn: (wish: Wish) =>
      once(JSON.stringify(wish), (id) => post(RunOrSeries, runsPath, { id, ...wish })),
    onSuccess(run) {
      client.setQueryData(runQuery(run.id).queryKey, run)
      return navigate({ to: '/scenario', search: { run: run.id } })
    },
    onError: () => client.invalidateQueries({ queryKey: scenarioMetaQuery.queryKey }),
  })
}
