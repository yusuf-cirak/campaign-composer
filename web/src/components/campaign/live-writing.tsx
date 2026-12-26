import { MailIcon, MessageSquareIcon, UsersIcon } from 'lucide-react'
import { type ReactNode, type Ref, useRef } from 'react'
import { acknowledgeUnsupported, retryGeneration } from '@/api/actions'
import type { Campaign } from '@/api/schema'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { useIntentKey } from '@/lib/intent-key'
import {
  answerLost,
  channelNames,
  formatNumber,
  generationError,
  needsAcknowledgement,
  requestError,
} from '@/lib/messages'
import { cn } from '@/lib/utils'
import { type CampaignDraft, draftLength } from '@/live/use-campaign-live'
import { useFollowWriting } from '@/live/use-follow-writing'
import { useTypedDraft } from '@/live/use-typed-draft'
import { AudienceBars } from './audience-bars'
import { EmailPreview, type EmailText, SmsPreview } from './message-preview'
import { Notice, Placeholder } from './notice'
import { useCampaignAction } from './use-campaign-action'

type Channel = Campaign['channels'][number]
type ChannelName = Channel['channel']
type Fields = Record<string, string>

const isRunning = ({ generation }: Campaign) =>
  generation?.status === 'running' || generation?.status === 'queued'

/** The channel the AI is on. It writes SMS first; email starts with its first letter. */
function channelBeingWritten(campaign: Campaign, fields: Fields | null): ChannelName | null {
  if (campaign.status !== 'ready' || !isRunning(campaign)) return null
  const waiting = campaign.channels.filter((c) => c.enabled && c.recipients > 0 && !c.content)
  const started = Object.keys(fields ?? {}).some((field) => field.startsWith('email.'))
  if (started) return 'email'
  return waiting[0]?.channel ?? null
}

/** The only text announced to screen readers while the AI writes (D52). */
function milestone(campaign: Campaign, writing: ChannelName | null, run: number): string {
  if (campaign.status === 'generating') return 'İstek okunuyor.'
  if (needsAcknowledgement(campaign)) return 'Uygulanamayan koşul için onayın bekleniyor.'
  if (writing) {
    const restarted = run > 1 ? 'Yazım yarıda kaldı, baştan yazılıyor. ' : ''
    return `${restarted}${channelNames[writing]} yazılıyor.`
  }
  if (campaign.generation?.status === 'failed') return 'Metinler yazılamadı.'
  if (campaign.channels.some((c) => c.enabled && !c.content)) return 'Metinler eksik.'
  return 'Metinler hazır.'
}

type Props = { campaign: Campaign; draft: CampaignDraft | null }

export function LiveWriting({ campaign, draft }: Props) {
  const typed = useTypedDraft(draft)
  const writing = channelBeingWritten(campaign, typed)
  const activeCard = useRef<HTMLElement>(null)
  const footer = useRef<HTMLDivElement>(null)
  useFollowWriting(activeCard, footer, writing && typed ? draftLength(typed) : 0)

  return (
    <div data-fit className="flex min-h-0 flex-1 flex-col">
      <h1 className="sr-only">Kampanya hazırlığı</h1>
      <div
        className={cn(
          'mx-auto grid w-full max-w-310 flex-1 content-start gap-4 px-4 py-3 sm:px-5 lg:content-stretch fit:min-h-0 fit:grid-rows-[minmax(0,1fr)]',
          needsAcknowledgement(campaign)
            ? 'lg:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)_minmax(0,1fr)]'
            : 'lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)_minmax(0,1.45fr)]',
        )}
      >
        <Card title="Kitle" icon={<UsersIcon />}>
          <p className="text-sm text-muted-foreground wrap-anywhere">{campaign.prompt}</p>
          {campaign.audience ? <Audience campaign={campaign} /> : <Placeholder>İstek okunuyor</Placeholder>}
        </Card>
        {(['sms', 'email'] as const).map((name) => {
          const channel = campaign.channels.find((c) => c.channel === name)
          return (
            <Card
              key={name}
              ref={writing === name ? activeCard : null}
              title={channelNames[name]}
              icon={name === 'sms' ? <MessageSquareIcon /> : <MailIcon />}
              busy={writing === name}
            >
              {channel ? (
                <Message campaign={campaign} channel={channel} typed={typed} writing={writing} />
              ) : (
                <Placeholder>Kitle belli olunca yazılacak.</Placeholder>
              )}
            </Card>
          )
        })}
      </div>
      <div ref={footer} className="sticky bottom-0 border-t border-foreground bg-background">
        <div className="mx-auto flex min-h-16 max-w-310 items-center gap-2 px-4 sm:px-5">
          {isRunning(campaign) ? <Spinner aria-hidden="true" role="presentation" /> : null}
          <p role="status" className="text-sm font-medium">
            {milestone(campaign, writing, campaign.generation?.run ?? 1)}
          </p>
        </div>
      </div>
    </div>
  )
}

type CardProps = {
  title: string
  icon: ReactNode
  busy?: boolean
  ref?: Ref<HTMLElement>
  children: ReactNode
}

function Card({ title, icon, busy, ref, children }: CardProps) {
  return (
    <section
      ref={ref}
      aria-label={title}
      aria-busy={busy}
      className="flex min-w-0 flex-col gap-3 rounded-2xl bg-card px-5 py-4 fit:min-h-0 fit:overflow-auto"
    >
      <div className="flex items-center gap-2.5 [&_svg]:size-5">
        <span aria-hidden="true">{icon}</span>
        <h2 className="text-xl font-semibold">{title}</h2>
      </div>
      {children}
    </section>
  )
}

function Audience({ campaign }: { campaign: Campaign }) {
  const { audience } = campaign
  if (!audience) return null
  return (
    <>
      <p className="text-lg leading-snug font-medium text-pretty">{audience.description}</p>
      {audience.unsupported.length > 0 ? <Unsupported campaign={campaign} audience={audience} /> : null}
      <AudienceBars campaign={campaign} />
    </>
  )
}

type UnsupportedProps = { campaign: Campaign; audience: NonNullable<Campaign['audience']> }

function Unsupported({ campaign, audience }: UnsupportedProps) {
  const { keyFor, finish } = useIntentKey()
  const intent = `${campaign.id}:${audience.unsupported.join('|')}`
  const acknowledge = useCampaignAction(campaign.id, async () => {
    try {
      await acknowledgeUnsupported(campaign, keyFor(intent))
      finish()
    } catch (error) {
      if (error instanceof Error && !answerLost(error)) finish()
      throw error
    }
  })
  return (
    <Notice tone="warning" title={`Bu koşul uygulanamıyor: ${audience.unsupported.join(', ')}`}>
      {audience.unsupported_acknowledged ? (
        <p>Bu koşul olmadan devam ediyorsun.</p>
      ) : (
        <>
          <p>
            Bu bilgi müşteri verisinde yok. Devam edersen mesaj, yukarıdaki kurala uyan{' '}
            {formatNumber(audience.unique_recipients)} kişinin hepsine gider.
          </p>
          {acknowledge.error ? (
            <p role="alert" className="text-sm text-destructive">
              {requestError(acknowledge.error)}
            </p>
          ) : null}
          <Button
            variant="outline"
            disabled={acknowledge.isPending || isRunning(campaign)}
            onClick={() => acknowledge.mutate()}
          >
            Bu koşul olmadan devam et
          </Button>
        </>
      )}
    </Notice>
  )
}

type MessageProps = {
  campaign: Campaign
  channel: Channel
  typed: Fields | null
  writing: ChannelName | null
}

function Message({ campaign, channel, typed, writing }: MessageProps) {
  const name = channelNames[channel.channel]
  if (!channel.enabled) return <Placeholder>{name} gönderilmeyecek.</Placeholder>
  if (channel.content) return <FinalText channel={channel} />
  if (channel.recipients === 0) {
    return <Placeholder>Bu kitlede {name} alacak kimse yok. {name} metni yazılmadı.</Placeholder>
  }
  if (needsAcknowledgement(campaign)) {
    return <Placeholder>Kitle onayını bekliyor. Onaylayınca metin yazılır.</Placeholder>
  }
  if (writing) {
    const text = typed && draftOf(channel.channel, typed, writing)
    if (text) return text
    return (
      <Placeholder>
        {writing === channel.channel ? 'AI yazmaya başlıyor.' : 'SMS bitince yazılacak.'}
      </Placeholder>
    )
  }
  if (campaign.generation?.status === 'failed') {
    // One retry writes every missing text, so only the first failed card offers it.
    const first = campaign.channels.find((c) => c.enabled && c.recipients > 0 && !c.content)
    if (first !== channel) {
      return <Placeholder>{name} metni de yazılamadı. Tekrar deneyince birlikte yazılır.</Placeholder>
    }
    return <WritingFailed campaign={campaign} generation={campaign.generation} name={name} />
  }
  return <Placeholder>Metin henüz yok.</Placeholder>
}

function FinalText({ channel }: { channel: Channel }) {
  if (!channel.content) return null
  return channel.channel === 'sms' ? (
    <SmsPreview text={channel.content.text} optOut={channel.content.opt_out_text} />
  ) : (
    <EmailPreview email={channel.content} optOut={channel.content.opt_out_text} />
  )
}

function draftOf(channel: ChannelName, fields: Fields, writing: ChannelName): ReactNode {
  if (channel === 'sms') {
    const text = fields['sms.text']
    return text ? <SmsPreview text={text} writing={writing === 'sms'} /> : null
  }
  if (!fields['email.subject']) return null
  const email: EmailText = {
    subject: fields['email.subject'],
    heading: fields['email.heading'] ?? '',
    paragraphs: Object.keys(fields)
      .filter((field) => field.startsWith('email.paragraphs.'))
      .map((field) => fields[field] ?? ''),
    button_text: fields['email.button_text'] ?? '',
  }
  return <EmailPreview email={email} />
}

type FailedProps = {
  campaign: Campaign
  generation: NonNullable<Campaign['generation']>
  name: string
}

function WritingFailed({ campaign, generation, name }: FailedProps) {
  const retry = useCampaignAction(campaign.id, () => retryGeneration(campaign.id, generation.id))
  return (
    <Notice tone="error" title={`${name} metni yazılamadı`}>
      <p>{generationError(generation.error)} Kitle olduğu gibi duruyor.</p>
      {retry.error ? (
        <p role="alert" className="text-sm text-destructive">
          {requestError(retry.error)}
        </p>
      ) : null}
      <Button variant="outline" disabled={retry.isPending} onClick={() => retry.mutate()}>
        Tekrar dene
      </Button>
    </Notice>
  )
}
