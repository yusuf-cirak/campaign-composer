import { type QueryClient, type QueryKey, useQueryClient } from '@tanstack/react-query'
import { useEffect, useEffectEvent, useState } from 'react'
import type * as z from 'zod'
import { ApiError, ContractError, get, parse } from '@/api/client'
import { LIVE_TIMINGS, type LiveEvent, type LiveStatus, openLiveConnection } from './connection'

type Dated = { server_time: string }

/**
 * Returns a writer that keeps the newest streamed state in the cache. A request already on its
 * way is cancelled first: its older answer, or its rollback, would otherwise replace the new state.
 * A state read before the one on screen is dropped: it would undo what the person just did.
 */
function cacheWriter<S extends Dated>(client: QueryClient, queryKey: QueryKey) {
  let latest: S | undefined
  return async (state: S) => {
    latest = state
    if (client.isFetching({ queryKey, exact: true })) {
      await client.cancelQueries({ queryKey, exact: true })
      if (latest !== state) return
    }
    const shown = client.getQueryData<S>(queryKey)
    if (shown && Date.parse(shown.server_time) > Date.parse(state.server_time)) return
    client.setQueryData(queryKey, state)
  }
}

type Options<T extends z.ZodType<Dated>> = {
  /** Answers with the state; its events are below it at /events. */
  path: string
  queryKey: QueryKey
  schema: T
  /** No more changes are expected, so the connection can end. */
  isFinal: (state: z.output<T>) => boolean
  onState?: (state: z.output<T>) => void
  onEvent?: (name: Exclude<LiveEvent, 'state'>, body: unknown) => void
  timings?: typeof LIVE_TIMINGS
}

/** Keeps one cache entry as fresh as the server (D52). */
export function useLiveState<T extends z.ZodType<Dated>>(options: Options<T>) {
  const { path, timings = LIVE_TIMINGS } = options
  const client = useQueryClient()
  const [status, setStatus] = useState<LiveStatus>('connecting')
  const [contractBroken, setContractBroken] = useState(false)

  const openWriter = useEffectEvent(() => cacheWriter<z.output<T>>(client, options.queryKey))
  const read = useEffectEvent((name: LiveEvent, body: unknown): z.output<T> | null => {
    if (name !== 'state') {
      options.onEvent?.(name, body)
      return null
    }
    const state = parse(options.schema, body, 'state event')
    options.onState?.(state)
    return state
  })
  const isFinal = useEffectEvent((state: z.output<T>) => options.isFinal(state))
  const poll = useEffectEvent(() =>
    client.query({
      queryKey: options.queryKey,
      queryFn: ({ signal }) => get(options.schema, path, signal),
      staleTime: 0,
    }),
  )

  useEffect(() => {
    const write = openWriter()
    const close = openLiveConnection({
      url: `${path}/events`,
      timings,
      onStatus: setStatus,
      onEvent(name, data) {
        try {
          const state = read(name, JSON.parse(data))
          if (!state) return false
          void write(state)
          setContractBroken(false)
          return isFinal(state)
        } catch (error) {
          console.error(error)
          setContractBroken(true)
          return false
        }
      },
      async poll() {
        try {
          const state = await poll()
          setContractBroken(false)
          return isFinal(state) ? 'final' : 'ok'
        } catch (error) {
          if (error instanceof ContractError) setContractBroken(true)
          return error instanceof ApiError && error.status === 404 ? 'gone' : 'ok'
        }
      },
    })
    return () => {
      close()
      setContractBroken(false)
    }
  }, [path, timings])

  return { status, contractBroken }
}
