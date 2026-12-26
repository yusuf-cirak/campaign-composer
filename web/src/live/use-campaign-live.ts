import { type QueryClient, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { ApiError, ContractError, parse } from '@/api/client'
import { campaignPath, campaignQuery } from '@/api/queries'
import { Campaign, Draft, DraftReset } from '@/api/schema'
import { LIVE_TIMINGS, type LiveStatus, openLiveConnection } from './connection'

export type CampaignDraft = {
  run: number
  /** Text per field, in the order the AI writes them. */
  fields: Record<string, string>
  /** How many characters were already written when the connection opened. */
  replayed: number
}

export const draftLength = (fields: Record<string, string>) =>
  Object.values(fields).reduce((sum, text) => sum + [...text].length, 0)

export function isFinal(campaign: Campaign): boolean {
  if (campaign.status === 'rejected') return true
  if (campaign.status === 'failed') return campaign.failure?.stage === 'expansion'
  return (
    campaign.status === 'completed' &&
    campaign.channels.every((c) => !c.delivery || c.delivery.counts.awaiting === 0)
  )
}

/**
 * Returns a writer that keeps the newest streamed state in the cache. A request already on its
 * way is cancelled first: its older answer, or its rollback, would otherwise replace the new state.
 * A state read before the one on screen is dropped: it would undo what the marketer just did.
 */
function cacheWriter(client: QueryClient, id: string) {
  const { queryKey } = campaignQuery(id)
  let latest: Campaign | undefined
  return async (campaign: Campaign) => {
    latest = campaign
    if (client.isFetching({ queryKey, exact: true })) {
      await client.cancelQueries({ queryKey, exact: true })
      if (latest !== campaign) return
    }
    const shown = client.getQueryData<Campaign>(queryKey)
    if (shown && Date.parse(shown.server_time) > Date.parse(campaign.server_time)) return
    client.setQueryData(queryKey, campaign)
  }
}

export function useCampaignLive(id: string, timings = LIVE_TIMINGS) {
  const client = useQueryClient()
  const [status, setStatus] = useState<LiveStatus>('connecting')
  const [draft, setDraft] = useState<CampaignDraft | null>(null)
  const [contractBroken, setContractBroken] = useState(false)

  useEffect(() => {
    const write = cacheWriter(client, id)

    function handle(name: 'state' | 'draft' | 'draft_reset', data: string): boolean {
      const json: unknown = JSON.parse(data)
      if (name === 'state') {
        const campaign = parse(Campaign, json, 'state event')
        void write(campaign)
        const { generation } = campaign
        if (generation?.status !== 'running' && generation?.status !== 'queued') setDraft(null)
        setContractBroken(false)
        return isFinal(campaign)
      }
      if (name === 'draft_reset') {
        setDraft({ run: parse(DraftReset, json, 'draft_reset event').run, fields: {}, replayed: 0 })
        return false
      }
      const { run, field, delta, replay } = parse(Draft, json, 'draft event')
      setDraft((previous) => {
        const known = previous?.run === run ? previous : { fields: {}, replayed: 0 }
        const fields: Record<string, string> = { ...known.fields }
        fields[field] = (fields[field] ?? '') + delta
        return { run, fields, replayed: replay ? draftLength(fields) : known.replayed }
      })
      return false
    }

    const close = openLiveConnection({
      url: `${campaignPath(id)}/events`,
      timings,
      onStatus: setStatus,
      onEvent(name, data) {
        try {
          return handle(name, data)
        } catch (error) {
          console.error(error)
          setContractBroken(true)
          return false
        }
      },
      async poll() {
        try {
          const campaign = await client.query({ ...campaignQuery(id), staleTime: 0 })
          setContractBroken(false)
          return isFinal(campaign) ? 'final' : 'ok'
        } catch (error) {
          if (error instanceof ContractError) setContractBroken(true)
          return error instanceof ApiError && error.status === 404 ? 'gone' : 'ok'
        }
      },
    })
    return () => {
      close()
      setDraft(null)
      setContractBroken(false)
    }
  }, [client, id, timings])

  return { status, draft, contractBroken }
}
