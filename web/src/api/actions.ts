import { campaignPath } from './queries'
import { post } from './client'
import { Campaign } from './schema'

export const createCampaign = (prompt: string, key: string) =>
  post(Campaign, '/api/campaigns', { prompt }, key)

export const acknowledgeUnsupported = ({ id, version }: Campaign, key: string) =>
  post(Campaign, `${campaignPath(id)}/acknowledge-unsupported`, { version }, key)

export const retryGeneration = (id: string, generationId: string) =>
  post(Campaign, `${campaignPath(id)}/generations/${encodeURIComponent(generationId)}/retry`, {})
