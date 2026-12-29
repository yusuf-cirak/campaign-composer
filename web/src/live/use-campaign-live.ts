import { useEffect, useState } from 'react'
import { parse } from '@/api/client'
import { campaignPath, campaignQuery } from '@/api/queries'
import { Campaign, Draft, DraftReset } from '@/api/schema'
import { LIVE_TIMINGS } from './connection'
import { useLiveState } from './use-live-state'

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

export function useCampaignLive(id: string, timings = LIVE_TIMINGS) {
  const [draft, setDraft] = useState<CampaignDraft | null>(null)
  useEffect(() => () => setDraft(null), [id])

  const live = useLiveState({
    path: campaignPath(id),
    queryKey: campaignQuery(id).queryKey,
    schema: Campaign,
    isFinal,
    timings,
    onState({ generation }) {
      if (generation?.status !== 'running' && generation?.status !== 'queued') setDraft(null)
    },
    onEvent(name, body) {
      if (name === 'draft_reset') {
        setDraft({ run: parse(DraftReset, body, 'draft_reset event').run, fields: {}, replayed: 0 })
        return
      }
      const { run, field, delta, replay } = parse(Draft, body, 'draft event')
      setDraft((previous) => {
        const known = previous?.run === run ? previous : { fields: {}, replayed: 0 }
        const fields: Record<string, string> = { ...known.fields }
        fields[field] = (fields[field] ?? '') + delta
        return { run, fields, replayed: replay ? draftLength(fields) : known.replayed }
      })
    },
  })

  return { ...live, draft }
}
