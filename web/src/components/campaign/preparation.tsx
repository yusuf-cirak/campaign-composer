import { useRef, useState } from 'react'
import type { Campaign } from '@/api/schema'
import { Spinner } from '@/components/ui/spinner'
import { channelNames, formatNumber, needsAcknowledgement } from '@/lib/messages'
import {
  busyWith,
  channelBeingWritten,
  type ChannelName,
  isRunning,
  launchBlockers,
  messageCounts,
  type Part,
  sameText,
} from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { type CampaignDraft, draftLength } from '@/live/use-campaign-live'
import { useFollowWriting } from '@/live/use-follow-writing'
import { useTypedDraft } from '@/live/use-typed-draft'
import { AudienceCard } from './audience'
import { goToCard } from './card'
import { LaunchButton } from './launch-button'
import { MessageCard } from './message-card'
import { type Edit, type Instruction, PreparationContext } from './preparation-context'
import { UnsavedGuard } from './unsaved-guard'

const closed: Instruction = { open: false, text: '' }

/** What the AI does now, or null. Screen readers hear this and never the text itself (D52). */
function progress(campaign: Campaign, writing: ChannelName | null): string | null {
  if (campaign.status === 'generating') return 'İstek okunuyor.'
  if (writing) {
    const restarted = campaign.generation?.restarted
      ? 'Yazım yarıda kaldı, baştan yazılıyor. '
      : ''
    return `${restarted}${channelNames[writing]} yazılıyor.`
  }
  const busy = busyWith(campaign)
  return busy && `${busy}.`
}

type Props = { campaign: Campaign; draft: CampaignDraft | null }

/** One screen: every text is written, read, corrected and launched where it first appeared (D50). */
export function Preparation({ campaign, draft }: Props) {
  const [instructions, setInstructions] = useState<Record<Part, Instruction>>({
    audience: closed,
    sms: closed,
    email: closed,
  })
  const [edits, setEdits] = useState<Partial<Record<ChannelName, Edit>>>({})
  const typed = useTypedDraft(draft)
  const writing = channelBeingWritten(campaign, typed)
  const footer = useRef<HTMLDivElement>(null)
  const activeCard = useRef<HTMLElement>(null)
  useFollowWriting(activeCard, footer, writing && typed ? draftLength(typed) : 0)

  const value = {
    campaign,
    typed,
    writing,
    instructions,
    setInstruction: (part: Part, change: Partial<Instruction>) =>
      setInstructions((all) => ({ ...all, [part]: { ...all[part], ...change } })),
    edits,
    setEdit: (channel: ChannelName, edit: Edit | null) =>
      setEdits(({ [channel]: _, ...others }) => (edit ? { ...others, [channel]: edit } : others)),
  }

  const doing = progress(campaign, writing)
  const blockers = launchBlockers(campaign, Object.keys(edits) as ChannelName[])
  const [blocker] = blockers
  const counts = messageCounts(campaign)

  return (
    <PreparationContext value={value}>
      <div data-fit className="flex min-h-0 flex-1 flex-col">
        <h1 className="sr-only">Kampanya hazırlığı</h1>
        <UnsavedGuard
          unsaved={Object.values(edits).some(({ mine, seen }) => !sameText(mine, seen))}
        />
        <div
          className={cn(
            'mx-auto grid w-full max-w-310 flex-1 content-start gap-4 px-4 py-3 sm:px-5 lg:content-stretch fit:min-h-0 fit:grid-rows-[minmax(0,1fr)]',
            needsAcknowledgement(campaign)
              ? 'lg:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)_minmax(0,1fr)]'
              : 'lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)_minmax(0,1.45fr)]',
          )}
        >
          <AudienceCard />
          <MessageCard name="sms" ref={writing === 'sms' ? activeCard : null} />
          <MessageCard name="email" ref={writing === 'email' ? activeCard : null} />
        </div>
        <div ref={footer} className="sticky bottom-0 border-t border-foreground bg-background">
          <div className="mx-auto flex min-h-16 max-w-310 flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2 sm:px-5">
            <div className="flex items-center gap-2 max-sm:basis-full sm:min-w-0 sm:flex-1">
              {doing ? <Spinner aria-hidden="true" role="presentation" /> : null}
              <div className="min-w-0 text-sm">
                <p id="launch-status" role="status" className="font-medium">
                  {doing ? (
                    <span className="shimmer">{doing}</span>
                  ) : blocker ? (
                    <button
                      type="button"
                      onClick={() => goToCard(blocker.part)}
                      className="cursor-pointer text-start underline decoration-input underline-offset-4 hover:decoration-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring pointer-coarse:min-h-11"
                    >
                      {blocker.text}
                      {blockers.length > 1 ? ` Ve ${blockers.length - 1} neden daha.` : ''}
                    </button>
                  ) : (
                    'Metinler hazır.'
                  )}
                </p>
                {campaign.audience && counts ? (
                  <p className="text-muted-foreground">
                    {counts}, {formatNumber(campaign.audience.unique_recipients)} farklı kişi
                  </p>
                ) : null}
              </div>
            </div>
            <LaunchButton blocked={isRunning(campaign) || blockers.length > 0} describedBy="launch-status" />
          </div>
        </div>
      </div>
    </PreparationContext>
  )
}
