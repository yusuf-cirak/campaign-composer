import { MailIcon, MessageSquareIcon, OctagonXIcon, PencilIcon, TriangleAlertIcon } from 'lucide-react'
import type { ReactNode, Ref } from 'react'
import { generateMissing, sendChange, setChannels } from '@/api/actions'
import type { Campaign } from '@/api/schema'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { useIntentKey } from '@/lib/intent-key'
import { channelNames, needsAcknowledgement } from '@/lib/messages'
import {
  busyWith,
  type Channel,
  type ChannelName,
  failedGeneration,
  findChannel,
  isRunning,
  issueTexts,
  missingTexts,
  textOf,
} from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { ActionError, Card, cardId } from './card'
import { InstructionBox, InstructionToggle } from './instruction'
import { MessageEditor } from './message-editor'
import { EmailPreview, type EmailText, SmsPreview } from './message-preview'
import { finalText, SmsMeter, SubjectMeter } from './message-text'
import { Placeholder } from './notice'
import { usePreparation } from './preparation-context'
import { RetryNotice } from './retry-notice'
import { useCampaignAction } from './use-campaign-action'

const accusative = { sms: "SMS'i", email: "Email'i" } as const

type Props = { name: ChannelName; ref?: Ref<HTMLElement> }

export function MessageCard({ name, ref }: Props) {
  const { campaign, typed, writing } = usePreparation()
  const channel = findChannel(campaign, name)
  const hasText = channel?.content || typed?.[name === 'sms' ? 'sms.text' : 'email.subject']
  const waits =
    !hasText &&
    (campaign.status === 'generating' || isRunning(campaign) || needsAcknowledgement(campaign))
  return (
    <Card
      ref={ref}
      id={cardId(name)}
      title={channelNames[name]}
      icon={name === 'sms' ? <MessageSquareIcon /> : <MailIcon />}
      action={<ChannelSwitch name={name} />}
      state={writing === name ? 'busy' : waits ? 'waiting' : undefined}
    >
      {channel ? (
        <Message channel={channel} />
      ) : (
        <Placeholder>Kitle belli olunca yazılacak.</Placeholder>
      )}
    </Card>
  )
}

function Message({ channel }: { channel: Channel }) {
  const { campaign, typed, writing, edits } = usePreparation()
  const { channel: id } = channel
  const name = channelNames[id]
  const edit = edits[id]
  if (!channel.enabled) {
    return (
      <Placeholder>
        {name} gönderilmeyecek.
        {channel.content ? ' Metin saklanıyor, kanalı açınca geri gelir.' : ''}
      </Placeholder>
    )
  }
  if (channel.recipients === 0) return <NoRecipients channel={channel} />
  // Unsaved text stays on screen even while the AI rewrites this message from another tab.
  if (edit) return <MessageEditor channel={channel} edit={edit} />
  const isWriting = writing === id
  if (isWriting || channel.content) {
    return (
      <>
        {(isWriting && typed && draftOf(id, typed, writing)) || finalText(channel, isWriting) || (
          <Placeholder>
            <p className="shimmer">AI yazmaya başlıyor</p>
          </Placeholder>
        )}
        {/* Keeps its place while the AI writes, so the text above does not move when it ends. */}
        <div
          className={cn(
            'grid min-h-9 shrink-0 gap-3 transition-opacity duration-200 pointer-coarse:min-h-11',
            isWriting && 'opacity-0',
          )}
        >
          {isWriting ? null : <TextActions channel={channel} />}
        </div>
        <InstructionBox part={id} />
      </>
    )
  }
  if (needsAcknowledgement(campaign)) {
    return <Placeholder>Kitle onayını bekliyor. Onaylayınca metin yazılır.</Placeholder>
  }
  if (writing) {
    return (
      (typed && draftOf(id, typed, writing)) ?? <Placeholder>SMS bitince yazılacak.</Placeholder>
    )
  }
  const failed = failedGeneration(campaign, 'content')
  // One request writes every missing text, so only the first card offers it.
  const first = missingTexts(campaign)[0] === channel
  if (failed) {
    return first ? (
      <RetryNotice
        campaignId={campaign.id}
        generation={failed}
        title={`${name} metni yazılamadı`}
        kept="Kitle olduğu gibi duruyor."
      />
    ) : (
      <Placeholder>{name} metni de yazılamadı. Tekrar deneyince birlikte yazılır.</Placeholder>
    )
  }
  return first ? (
    <GenerateMissing />
  ) : (
    <Placeholder>Metin henüz yok. SMS ile birlikte yazılır.</Placeholder>
  )
}

function TextActions({ channel }: { channel: Channel }) {
  const { campaign, setEdit } = usePreparation()
  const { channel: id, content } = channel
  const text = textOf(channel)
  if (!content || !text) return null
  const failed = failedGeneration(campaign, `${id}_revision`)
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <div className="-ml-2 flex flex-wrap gap-x-1">
          <InstructionToggle part={id} />
          <Button
            variant="ghost"
            size="quiet"
            onClick={() => setEdit(id, { seen: text, mine: text })}
          >
            <PencilIcon data-icon="inline-start" />
            Elle düzelt
          </Button>
        </div>
        {channel.channel === 'sms' ? (
          <SmsMeter text={text.text ?? ''} optOut={content.opt_out_text} />
        ) : (
          <SubjectMeter subject={text.subject ?? ''} />
        )}
      </div>
      <Issues channel={channel} />
      {failed ? (
        <RetryNotice
          campaignId={campaign.id}
          generation={failed}
          title={`${channelNames[id]} değiştirilemedi`}
          kept="Önceki metin duruyor."
        />
      ) : null}
    </>
  )
}

function Issues({ channel }: { channel: Channel }) {
  const errors = issueTexts(channel, 'error')
  const warnings = issueTexts(channel, 'warning')
  if (errors.length + warnings.length === 0) return null
  return (
    <ul className="grid gap-1 text-sm font-medium [&_svg]:mt-0.5 [&_svg]:size-4 [&_svg]:shrink-0">
      {errors.map((text) => (
        <li key={text} className="flex gap-1.5 text-destructive">
          <OctagonXIcon aria-hidden="true" />
          {text}
        </li>
      ))}
      {warnings.map((text) => (
        <li key={text} className="flex gap-1.5">
          <TriangleAlertIcon aria-hidden="true" />
          {text}
        </li>
      ))}
    </ul>
  )
}

const selected = ({ channels }: Campaign) =>
  channels.filter((c) => c.enabled).map((c) => c.channel)

function useChannelSwitch(name: ChannelName) {
  const { campaign } = usePreparation()
  return useCampaignAction<boolean>(campaign.id, (enabled) =>
    sendChange(campaign, selected, (c) =>
      setChannels(
        c,
        c.channels
          .filter((other) => (other.channel === name ? enabled : other.enabled))
          .map((other) => other.channel),
      ),
    ),
  )
}

function ChannelSwitch({ name }: { name: ChannelName }) {
  const { campaign } = usePreparation()
  const change = useChannelSwitch(name)
  const channel = findChannel(campaign, name)
  if (!channel) return null
  const busy = busyWith(campaign)
  const checked = change.isPending ? change.variables : channel.enabled
  return (
    <div className="grid justify-items-end">
      <label className="flex min-h-11 cursor-pointer items-center gap-2.5 text-sm has-data-disabled:cursor-not-allowed has-data-disabled:text-muted-foreground">
        {checked ? 'Açık' : 'Kapalı'}
        <Switch
          aria-label={`${channelNames[name]} kanalı`}
          aria-describedby={busy ? 'launch-status' : undefined}
          checked={checked}
          disabled={!!busy}
          onCheckedChange={(next) => change.run(next)}
        />
      </label>
      <ActionError error={change.error} />
    </div>
  )
}

function NoRecipients({ channel }: { channel: Channel }) {
  const { campaign } = usePreparation()
  const turnOff = useChannelSwitch(channel.channel)
  const name = channelNames[channel.channel]
  return (
    <Placeholder>
      <p>
        <b className="font-semibold text-foreground">Bu kitlede {name} alacak kimse yok.</b>
        <br />
        {channel.content
          ? 'Kanalı kapatırsan metin saklanır.'
          : `${name} metni yazılmadı. Kanalı kapatırsan kampanyayı diğer kanalla başlatabilirsin.`}
      </p>
      <ActionError error={turnOff.error} />
      <Button
        variant="outline"
        disabled={!!busyWith(campaign) || turnOff.isPending}
        onClick={() => turnOff.run(false)}
      >
        {accusative[channel.channel]} kapat
      </Button>
    </Placeholder>
  )
}

function GenerateMissing() {
  const { campaign } = usePreparation()
  const withKey = useIntentKey()
  const generate = useCampaignAction(campaign.id, () =>
    withKey('generate', (key) =>
      sendChange(
        campaign,
        (c) => [c.audience?.description, missingTexts(c).map(({ channel }) => channel)],
        (c) => generateMissing(c, key),
      ),
    ),
  )
  const busy = busyWith(campaign)
  return (
    <Placeholder>
      <p>
        <b className="font-semibold text-foreground">Metin henüz yok.</b>
        <br />
        Kanalı açmak metin yazdırmaz, düğmeye basınca yazılır.
      </p>
      <ActionError error={generate.error} />
      <Button
        variant="outline"
        disabled={!!busy || generate.isPending}
        onClick={() => generate.run()}
      >
        Metni üret
      </Button>
      {busy ? <p className="text-sm">{busy}, bitince üretebilirsin.</p> : null}
    </Placeholder>
  )
}

function draftOf(
  channel: ChannelName,
  fields: Record<string, string>,
  writing: ChannelName,
): ReactNode {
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
