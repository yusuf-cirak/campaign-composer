import { channelNames, formatNumber, needsAcknowledgement } from '@/lib/messages'
import {
  audienceBlockers,
  type ChannelName,
  isRunning,
  issueTexts,
  launchBlockers,
  missingTexts,
} from '@/lib/preparation'
import type { Campaign } from '@/api/schema'
import { cn } from '@/lib/utils'
import { usePreparation } from './preparation-context'

/** 0 is the live writing screen; 1 to 3 are the numbered steps (D50). */
export type Step = 0 | 1 | 2 | 3
type Status = { text: string; tone?: 'attention' | 'error' }

function audienceStatus(campaign: Campaign): Status {
  if (!campaign.audience) return { text: 'İstek okunuyor' }
  if (needsAcknowledgement(campaign)) return { text: 'Onayın gerekiyor', tone: 'attention' }
  if (campaign.generation?.kind === 'audience_revision' && isRunning(campaign))
    return { text: 'Yeniden sayılıyor' }
  return { text: `${formatNumber(campaign.audience.unique_recipients)} farklı kişi` }
}

function messagesStatus(campaign: Campaign, editing: readonly ChannelName[]): Status {
  const enabled = campaign.channels.filter((c) => c.enabled)
  if (audienceBlockers(campaign).length > 0) return { text: 'Önce kitle' }
  if (isRunning(campaign)) return { text: 'AI yazıyor' }
  if (enabled.length === 0) return { text: 'İki kanal da kapalı', tone: 'attention' }
  if (enabled.some((c) => editing.includes(c.channel)))
    return { text: 'Kaydedilmedi', tone: 'attention' }
  const nobody = enabled.find((c) => c.recipients === 0)
  if (nobody) return { text: `${channelNames[nobody.channel]} için 0 kişi`, tone: 'attention' }
  if (missingTexts(campaign).length > 0)
    return campaign.generation?.kind === 'content' && campaign.generation.status === 'failed'
      ? { text: 'Yazılamadı', tone: 'error' }
      : { text: 'Metin eksik', tone: 'attention' }
  const invalid = enabled.find((c) => issueTexts(c, 'error').length > 0)
  if (invalid) return { text: `${channelNames[invalid.channel]} düzeltilmeli`, tone: 'error' }
  return { text: `${enabled.map((c) => channelNames[c.channel]).join(' ve ')} yazıldı` }
}

type Props = { step: Step; onStep: (step: Step) => void }

export function Steps({ step, onStep }: Props) {
  const { campaign, edits } = usePreparation()
  const editing = Object.keys(edits) as ChannelName[]
  const canReview = launchBlockers(campaign, editing).length === 0
  const steps = [
    { name: 'Kitle', open: !!campaign.audience, status: audienceStatus(campaign) },
    {
      name: 'Mesajlar',
      open: audienceBlockers(campaign).length === 0,
      status: messagesStatus(campaign, editing),
    },
    {
      name: 'Kontrol',
      open: canReview,
      status: { text: canReview ? 'Başlatmaya hazır' : 'Önce diğerleri bitmeli' } as Status,
    },
  ]
  return (
    <ol
      aria-label="Adımlar"
      className="mx-auto grid w-full max-w-310 grid-cols-3 gap-1.5 px-4 pt-1 sm:gap-2 sm:px-5"
    >
      {steps.map(({ name, open, status }, index) => {
        const number = (index + 1) as Step
        const current = step === number
        return (
          <li key={name}>
            <button
              type="button"
              aria-current={current ? 'step' : undefined}
              disabled={!open && !current}
              onClick={() => onStep(number)}
              className="flex h-full min-h-13 w-full cursor-pointer items-center gap-3 rounded-lg border bg-background px-2.5 py-1.5 text-start leading-tight transition-colors hover:not-disabled:bg-card focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:text-muted-foreground aria-[current=step]:border-foreground aria-[current=step]:ring-1 aria-[current=step]:ring-foreground motion-reduce:transition-none sm:px-3.5"
            >
              <span
                className={cn(
                  'hidden size-7 shrink-0 place-items-center rounded-full border-[1.5px] border-current text-sm font-semibold sm:grid',
                  current && 'bg-primary text-primary-foreground',
                )}
              >
                {number}
              </span>
              <span className="min-w-0">
                <b className="block font-semibold">{name}</b>
                <span
                  className={cn(
                    'block text-sm wrap-anywhere text-muted-foreground',
                    status.tone === 'attention' && 'font-medium text-foreground',
                    status.tone === 'error' && 'font-medium text-destructive',
                  )}
                >
                  {status.text}
                </span>
              </span>
            </button>
          </li>
        )
      })}
    </ol>
  )
}
