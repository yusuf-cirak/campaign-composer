import { queryOptions } from '@tanstack/react-query'
import { get } from './client'
import { Campaign, CampaignList, Meta } from './schema'

export const campaignPath = (id: string) => `/api/campaigns/${encodeURIComponent(id)}`

export const metaQuery = queryOptions({
  queryKey: ['meta'],
  queryFn: ({ signal }) => get(Meta, '/api/meta', signal),
  staleTime: Infinity,
})

export const campaignListQuery = queryOptions({
  queryKey: ['campaigns'],
  queryFn: ({ signal }) => get(CampaignList, '/api/campaigns', signal),
})

/** The live connection keeps this entry fresh, so Query never refetches it on its own (D52). */
export const campaignQuery = (id: string) =>
  queryOptions({
    queryKey: ['campaign', id],
    queryFn: ({ signal }) => get(Campaign, campaignPath(id), signal),
    staleTime: Infinity,
  })
