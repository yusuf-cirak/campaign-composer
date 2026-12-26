import { useEffect, useRef, useState } from 'react'
import type { Campaign } from '@/api/schema'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import {
  audienceBlockers,
  type ChannelName,
  isRunning,
  launchBlockers,
  missingTexts,
  type Part,
  sameText,
} from '@/lib/preparation'
import type { CampaignDraft } from '@/live/use-campaign-live'
import { useTypedDraft } from '@/live/use-typed-draft'
import { AudienceStep } from './audience'
import { LaunchButton } from './launch-button'
import { channelBeingWritten, LiveWriting, milestone } from './live-writing'
import { ChannelSwitch, MessageCard } from './message-card'
import { type Edit, type Instruction, PreparationContext } from './preparation-context'
import { ReviewStep } from './review-step'
import { type Step, Steps } from './steps'
import { UnsavedGuard } from './unsaved-guard'

const closed: Instruction = { open: false, text: '' }
const stepNames = ['Canlı yazım', '1. adım', '2. adım', '3. adım']
const nextLabels = ['Kitleyi kontrol et', 'Mesajlara geç', 'Kontrole geç']

type Props = { campaign: Campaign; draft: CampaignDraft | null }

/** Live writing first, then three steps. Which steps are open is derived, never stored (D50). */
export function Preparation({ campaign, draft }: Props) {
  const [step, setStep] = useState<Step>(() =>
    campaign.status === 'generating' || missingTexts(campaign).length > 0 ? 0 : 1,
  )
  const [instructions, setInstructions] = useState<Record<Part, Instruction>>({
    audience: closed,
    sms: closed,
    email: closed,
  })
  const [edits, setEdits] = useState<Partial<Record<ChannelName, Edit>>>({})
  const typed = useTypedDraft(draft)
  const writing = channelBeingWritten(campaign, typed)
  const footer = useRef<HTMLDivElement>(null)
  const stage = useRef<HTMLDivElement>(null)
  const shown = useRef(step)

  // The keyboard and the reader start at the top of the new step.
  useEffect(() => {
    if (shown.current === step) return
    shown.current = step
    stage.current?.focus({ preventScroll: true })
    scrollTo({ top: 0, behavior: 'instant' })
  }, [step])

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
    showLive: () => setStep(0),
  }

  const running = isRunning(campaign)
  const toLaunch = launchBlockers(campaign, Object.keys(edits) as ChannelName[])
  const blockers = step <= 1 ? audienceBlockers(campaign) : toLaunch
  const blocked = blockers.length > 0 || (step === 0 && running)

  let status = blockers[0] ?? ''
  if (step === 0) status = milestone(campaign, writing)
  else if (blockers.length > 1) status += ` Ve ${blockers.length - 1} neden daha.`
  else if (!status && step === 1 && running) status = 'Metinler arka planda yazılıyor.'
  else if (!status && step === 3) status = 'Göndermeden önce onayın sorulacak.'

  return (
    <PreparationContext value={value}>
      <div data-fit className="flex min-h-0 flex-1 flex-col">
        <h1 className="sr-only">Kampanya hazırlığı</h1>
        <UnsavedGuard
          unsaved={Object.values(edits).some(({ mine, seen }) => !sameText(mine, seen))}
        />
        <Steps step={step} onStep={setStep} />
        <div
          ref={stage}
          role="group"
          aria-label={stepNames[step]}
          tabIndex={-1}
          className="mx-auto grid w-full max-w-310 flex-1 px-4 py-3 outline-none sm:px-5 fit:min-h-0 fit:grid-rows-[minmax(0,1fr)]"
        >
          {step === 0 ? <LiveWriting footer={footer} /> : null}
          {step === 1 ? <AudienceStep /> : null}
          {step === 2 ? (
            <div className="grid content-start gap-4 lg:grid-cols-[minmax(0,5fr)_minmax(0,8fr)] fit:min-h-0 fit:grid-rows-[minmax(0,1fr)] fit:content-stretch">
              <MessageCard name="sms" action={<ChannelSwitch name="sms" />} />
              <MessageCard name="email" action={<ChannelSwitch name="email" />} />
            </div>
          ) : null}
          {step === 3 ? <ReviewStep /> : null}
        </div>
        <div ref={footer} className="sticky bottom-0 border-t border-foreground bg-background">
          <div className="mx-auto flex min-h-16 max-w-310 flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2 sm:px-5">
            {step > 1 ? (
              <Button variant="outline" onClick={() => setStep((step - 1) as Step)}>
                Geri
              </Button>
            ) : null}
            <div className="flex items-center gap-2 max-sm:order-first max-sm:basis-full sm:min-w-0 sm:flex-1">
              {running ? <Spinner aria-hidden="true" role="presentation" /> : null}
              <p id="step-status" role="status" className="text-sm font-medium">
                {status}
              </p>
            </div>
            {step === 3 ? (
              <LaunchButton blocked={blocked} describedBy="step-status" />
            ) : (
              <Button
                className="max-sm:flex-1"
                disabled={blocked}
                aria-describedby="step-status"
                onClick={() => setStep((step + 1) as Step)}
              >
                {nextLabels[step]}
              </Button>
            )}
          </div>
        </div>
      </div>
    </PreparationContext>
  )
}
