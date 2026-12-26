import { answerLost } from '@/lib/messages'
import { get, hasCode, patch, post } from './client'
import { campaignPath } from './queries'
import { Campaign } from './schema'

type ChannelName = Campaign['channels'][number]['channel']
export type RevisionTarget = 'audience' | ChannelName

export const createCampaign = (prompt: string, key: string) =>
  post(Campaign, '/api/campaigns', { prompt }, key)

export const acknowledgeUnsupported = ({ id, version }: Campaign, key: string) =>
  post(Campaign, `${campaignPath(id)}/acknowledge-unsupported`, { version }, key)

export const retryGeneration = (id: string, generationId: string) =>
  post(Campaign, `${campaignPath(id)}/generations/${encodeURIComponent(generationId)}/retry`, {})

export const revise = (
  { id, version }: Campaign,
  target: RevisionTarget,
  instruction: string,
  key: string,
) => {
  const part = target === 'audience' ? 'audience' : `content/${target}`
  return post(Campaign, `${campaignPath(id)}/${part}/revise`, { version, instruction }, key)
}

export const generateMissing = ({ id, version }: Campaign, key: string) =>
  post(Campaign, `${campaignPath(id)}/content/generate`, { version }, key)

export const saveContent = ({ id, version }: Campaign, channel: ChannelName, content: object) =>
  patch(Campaign, `${campaignPath(id)}/content/${channel}`, { version, ...content })

export const setChannels = ({ id, version }: Campaign, channels: ChannelName[]) =>
  patch(Campaign, `${campaignPath(id)}/channels`, { version, channels })

export const setIncludeBlocked = ({ id, version }: Campaign, include_blocked: boolean) =>
  patch(Campaign, `${campaignPath(id)}/audience`, { version, include_blocked })

const channelPath = (id: string, channel: ChannelName) => `${campaignPath(id)}/channels/${channel}`

export const pauseChannel = (id: string, channel: ChannelName) =>
  post(Campaign, `${channelPath(id, channel)}/pause`, {})

/** `paused_at` goes back exactly as it came: a late request must not touch a newer pause (spec §6). */
export const decidePause = (
  id: string,
  channel: ChannelName,
  decision: 'resume' | 'finish',
  paused_at: string,
) => post(Campaign, `${channelPath(id, channel)}/${decision}`, { paused_at })

/** The launch request got no answer. `status` is what the server says now, null if it is silent. */
export class LaunchUnconfirmed extends Error {
  readonly status: Campaign['status'] | null

  constructor(status: Campaign['status'] | null) {
    super(`Launch unconfirmed: ${status}`)
    this.name = 'LaunchUnconfirmed'
    this.status = status
  }
}

/** Never repeats the request. After a lost answer it asks what really happened (D48). */
export async function launch(id: string, version: number): Promise<void> {
  try {
    await post(Campaign, `${campaignPath(id)}/launch`, { version })
  } catch (error) {
    if (!(error instanceof Error) || !answerLost(error)) throw error
    const now = await get(Campaign, campaignPath(id)).catch(() => null)
    if (!now || now.status === 'ready') throw new LaunchUnconfirmed(now?.status ?? null)
  }
}

/**
 * Sends a change made on `seen`. If the campaign moved on meanwhile but the changed part is still
 * the same, repeats it once on the current version; otherwise the marketer decides.
 */
export async function sendChange<T>(
  seen: Campaign,
  part: (campaign: Campaign) => unknown,
  send: (campaign: Campaign) => Promise<T>,
): Promise<T> {
  try {
    return await send(seen)
  } catch (error) {
    if (!hasCode(error, 'stale_version')) throw error
    const now = await get(Campaign, campaignPath(seen.id))
    if (JSON.stringify(part(now)) !== JSON.stringify(part(seen))) throw error
    return send(now)
  }
}
