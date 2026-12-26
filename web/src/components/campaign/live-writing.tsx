import { UsersIcon } from 'lucide-react'
import { type RefObject, useRef } from 'react'
import { channelNames, needsAcknowledgement } from '@/lib/messages'
import { busyWith, type ChannelName, isRunning, missingTexts } from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { draftLength } from '@/live/use-campaign-live'
import { useFollowWriting } from '@/live/use-follow-writing'
import type { Campaign } from '@/api/schema'
import { AudienceRule } from './audience'
import { AudienceBars } from './audience-bars'
import { Card } from './card'
import { MessageCard } from './message-card'
import { Placeholder } from './notice'
import { usePreparation } from './preparation-context'

/** The channel the AI is on. It writes SMS first; email starts with its first letter. */
export function channelBeingWritten(
  campaign: Campaign,
  fields: Record<string, string> | null,
): ChannelName | null {
  if (campaign.status !== 'ready' || !isRunning(campaign)) return null
  if (campaign.generation?.kind === 'sms_revision') return 'sms'
  if (campaign.generation?.kind === 'email_revision') return 'email'
  if (campaign.generation?.kind === 'audience_revision') return null
  if (Object.keys(fields ?? {}).some((field) => field.startsWith('email.'))) return 'email'
  return missingTexts(campaign)[0]?.channel ?? null
}

/** The only text announced to screen readers while the AI writes (D52). */
export function milestone(campaign: Campaign, writing: ChannelName | null): string {
  if (campaign.status === 'generating') return 'İstek okunuyor.'
  if (needsAcknowledgement(campaign)) return 'Uygulanamayan koşul için onayın bekleniyor.'
  if (writing) {
    const restarted = campaign.generation?.restarted
      ? 'Yazım yarıda kaldı, baştan yazılıyor. '
      : ''
    return `${restarted}${channelNames[writing]} yazılıyor.`
  }
  const busy = busyWith(campaign)
  if (busy) return `${busy}.`
  if (missingTexts(campaign).length > 0)
    return campaign.generation?.status === 'failed' ? 'Metinler yazılamadı.' : 'Metinler eksik.'
  return 'Metinler hazır.'
}

export function LiveWriting({ footer }: { footer: RefObject<HTMLElement | null> }) {
  const { campaign, typed, writing } = usePreparation()
  const activeCard = useRef<HTMLElement>(null)
  useFollowWriting(activeCard, footer, writing && typed ? draftLength(typed) : 0)

  return (
    <div
      className={cn(
        'grid content-start gap-4 lg:content-stretch fit:min-h-0 fit:grid-rows-[minmax(0,1fr)]',
        needsAcknowledgement(campaign)
          ? 'lg:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)_minmax(0,1fr)]'
          : 'lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)_minmax(0,1.45fr)]',
      )}
    >
      <Card title="Kitle" icon={<UsersIcon />}>
        <p className="text-sm text-muted-foreground wrap-anywhere">{campaign.prompt}</p>
        {campaign.audience ? (
          <>
            <AudienceRule />
            <AudienceBars campaign={campaign} />
          </>
        ) : (
          <Placeholder>İstek okunuyor</Placeholder>
        )}
      </Card>
      <MessageCard name="sms" ref={writing === 'sms' ? activeCard : null} />
      <MessageCard name="email" ref={writing === 'email' ? activeCard : null} />
    </div>
  )
}
