import { ChevronDownIcon, UsersIcon } from 'lucide-react'
import { useState } from 'react'
import { acknowledgeUnsupported, sendChange, setIncludeBlocked } from '@/api/actions'
import type { Campaign } from '@/api/schema'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { useIntentKey } from '@/lib/intent-key'
import { blockReason, formatNumber } from '@/lib/messages'
import {
  blockedText,
  blockedTotal,
  busyWith,
  failedGeneration,
  isRunning,
} from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { AudienceBars } from './audience-bars'
import { ActionError, Card, cardId } from './card'
import { InstructionBox, InstructionToggle } from './instruction'
import { Notice, Placeholder } from './notice'
import { usePreparation } from './preparation-context'
import { RetryNotice } from './retry-notice'
import { useCampaignAction } from './use-campaign-action'

/** Who gets the campaign: the request, the rule made from it, the numbers and the way to change it. */
export function AudienceCard() {
  const { campaign, instructions } = usePreparation()
  const { audience } = campaign
  const failed = failedGeneration(campaign, 'audience_revision')
  const recounting = isRunning(campaign) && campaign.generation?.kind === 'audience_revision'
  return (
    <Card
      id={cardId('audience')}
      title="Kitle"
      icon={<UsersIcon />}
      state={!audience || recounting ? 'busy' : undefined}
    >
      <Request text={campaign.prompt} />
      {audience ? (
        <>
          <div
            className={cn(
              'grid gap-4 transition-opacity duration-200',
              recounting && 'opacity-50',
            )}
          >
            <p className="text-lg leading-snug font-medium text-pretty wrap-anywhere">
              {audience.description}
            </p>
            {audience.unsupported.length > 0 ? <Unsupported audience={audience} /> : null}
            <AudienceBars campaign={campaign} />
            <BlockedAddresses />
          </div>
          {failed ? (
            <RetryNotice
              campaignId={campaign.id}
              generation={failed}
              title="Kitle değiştirilemedi"
              kept="Önceki kitle duruyor."
            />
          ) : null}
          {instructions.audience.open || !isRunning(campaign) ? (
            <div className="-ml-2">
              <InstructionToggle part="audience" />
            </div>
          ) : null}
          <InstructionBox part="audience" />
        </>
      ) : (
        <Placeholder>
          <p className="shimmer">İstek okunuyor</p>
        </Placeholder>
      )}
    </Card>
  )
}

const LONG_REQUEST = 200

/** A long request must not push the rule and the numbers out of the card. */
function Request({ text }: { text: string }) {
  const [open, setOpen] = useState(false)
  const long = text.length > LONG_REQUEST || text.split('\n').length > 4
  return (
    <div className="grid justify-items-start text-sm">
      <p
        className={cn(
          'whitespace-pre-line text-muted-foreground wrap-anywhere',
          long && !open && 'line-clamp-4',
        )}
      >
        {text}
      </p>
      {long ? (
        <Button
          variant="ghost"
          size="quiet"
          className="-ml-2"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? 'İsteği kısalt' : 'İsteğin tamamı'}
        </Button>
      ) : null}
    </div>
  )
}

function Unsupported({ audience }: { audience: NonNullable<Campaign['audience']> }) {
  const { campaign } = usePreparation()
  const withKey = useIntentKey()
  const acknowledge = useCampaignAction(campaign.id, () =>
    withKey(audience.unsupported.join('|'), (key) =>
      // The marketer accepts this rule and this number of people, nothing else.
      sendChange(
        campaign,
        ({ audience }) => [audience?.description, audience?.unsupported],
        (c) => acknowledgeUnsupported(c, key),
      ),
    ),
  )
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
          <ActionError error={acknowledge.error} />
          <Button
            variant="outline"
            className="max-w-full whitespace-normal"
            disabled={acknowledge.isPending || isRunning(campaign)}
            onClick={() => acknowledge.run()}
          >
            Bu koşul olmadan devam et
          </Button>
        </>
      )}
    </Notice>
  )
}

function BlockedAddresses() {
  const { campaign } = usePreparation()
  const included = campaign.audience?.include_blocked ?? false
  const change = useCampaignAction<boolean>(campaign.id, (next) =>
    sendChange(
      campaign,
      (c) => c.audience?.include_blocked,
      (c) => setIncludeBlocked(c, next),
    ),
  )
  const channels = campaign.channels.filter((c) => c.enabled && blockedTotal(c) > 0)
  if (channels.length === 0) return null
  const busy = busyWith(campaign)
  return (
    <details className="group text-sm">
      <summary className="flex min-h-9 cursor-pointer list-none items-center gap-2 rounded-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring pointer-coarse:min-h-11 [&::-webkit-details-marker]:hidden">
        <span className="min-w-0 flex-1">
          {channels.map(blockedText).join(' ve ')}{' '}
          {included ? 'bu kampanyada denenecek' : 'kitleye girmedi'}
        </span>
        <ChevronDownIcon
          aria-hidden="true"
          className="size-4 shrink-0 transition-transform duration-200 group-open:rotate-180"
        />
      </summary>
      <ul className="pt-1">
        {channels.flatMap(({ channel, blocked }) =>
          blocked.map(({ reason, count }) => (
            <li key={`${channel}-${reason}`} className="flex gap-2">
              <b className="min-w-[4ch] text-end font-semibold">{formatNumber(count)}</b>
              {blockReason(reason)}
            </li>
          )),
        )}
      </ul>
      <label className="flex min-h-11 cursor-pointer items-center gap-2.5 has-data-disabled:cursor-not-allowed has-data-disabled:text-muted-foreground">
        <Switch
          checked={change.isPending ? change.variables : included}
          disabled={!!busy}
          onCheckedChange={(next) => change.run(next)}
        />
        Kapalı adresleri de dene
      </label>
      {busy ? (
        <p className="text-muted-foreground">{busy}, bitince değiştirebilirsin.</p>
      ) : null}
      <ActionError error={change.error} />
    </details>
  )
}
