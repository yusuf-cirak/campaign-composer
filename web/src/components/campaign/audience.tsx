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
  missingTexts,
} from '@/lib/preparation'
import { AudienceBars } from './audience-bars'
import { ActionError } from './card'
import { InstructionBox, InstructionToggle } from './instruction'
import { Notice } from './notice'
import { usePreparation } from './preparation-context'
import { RetryNotice } from './retry-notice'
import { useCampaignAction } from './use-campaign-action'

/** The rule in words, its open questions, and the way to change it. */
export function AudienceRule() {
  const { campaign, instructions } = usePreparation()
  const { audience } = campaign
  if (!audience) return null
  const failed = failedGeneration(campaign, 'audience_revision')
  return (
    <>
      <p className="text-lg leading-snug font-medium text-pretty wrap-anywhere">
        {audience.description}
      </p>
      {audience.everyone || audience.unsupported.length > 0 ? (
        <NeedsApproval audience={audience} />
      ) : null}
      {failed ? (
        <RetryNotice
          campaignId={campaign.id}
          generation={failed}
          title="Kitle değiştirilemedi"
          kept="Önceki kitle duruyor."
        />
      ) : null}
      {instructions.audience.open || !isRunning(campaign) ? (
        <>
          <div className="-ml-2">
            <InstructionToggle part="audience" />
          </div>
          <InstructionBox part="audience" />
        </>
      ) : null}
    </>
  )
}

/** A left out condition, or a rule that selects everybody: both wait for the marketer's word (D4, D12). */
function NeedsApproval({ audience }: { audience: NonNullable<Campaign['audience']> }) {
  const { campaign, showLive } = usePreparation()
  const withKey = useIntentKey()
  const acknowledge = useCampaignAction(
    campaign.id,
    () =>
      withKey([audience.everyone, ...audience.unsupported].join('|'), (key) =>
        // The marketer accepts this rule and this number of people, nothing else.
        sendChange(
          campaign,
          ({ audience }) => [audience?.description, audience?.unsupported],
          (c) => acknowledgeUnsupported(c, key),
        ),
      ),
    () => {
      if (missingTexts(campaign).length > 0) showLive()
    },
  )
  return (
    <Notice
      tone="warning"
      title={
        audience.everyone
          ? 'Bu kampanya bütün müşterilere gidecek'
          : `Bu koşul uygulanamıyor: ${audience.unsupported.join(', ')}`
      }
    >
      {audience.everyone && audience.unsupported.length > 0 ? (
        <p>Uygulanmayan koşul: {audience.unsupported.join(', ')}.</p>
      ) : null}
      {audience.unsupported_acknowledged ? (
        <p>
          {audience.everyone ? 'Bütün müşterileri onayladın.' : 'Bu koşul olmadan devam ediyorsun.'}
        </p>
      ) : (
        <>
          <p>
            {audience.everyone
              ? 'İsteğin bu değilse onaylama, kitleyi değiştir. '
              : 'Bu koşul kurala girmedi. '}
            Devam edersen mesaj, yukarıdaki kurala uyan {formatNumber(audience.unique_recipients)}{' '}
            kişinin hepsine gider.
          </p>
          <ActionError error={acknowledge.error} />
          <Button
            variant="outline"
            className="max-w-full whitespace-normal"
            disabled={acknowledge.isPending || isRunning(campaign)}
            onClick={() => acknowledge.run()}
          >
            {audience.everyone ? 'Evet, bütün müşteriler' : 'Bu koşul olmadan devam et'}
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
    <div className="grid justify-items-start gap-2">
      <p className="font-medium">
        {channels.map(blockedText).join(' ve ')}{' '}
        {included ? 'bu kampanyada denenecek' : 'kitleye girmedi'}
      </p>
      <ul className="text-sm">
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
        <p className="text-sm text-muted-foreground">{busy}, bitince değiştirebilirsin.</p>
      ) : null}
      <ActionError error={change.error} />
    </div>
  )
}

export function AudienceStep() {
  const { campaign } = usePreparation()
  return (
    <section
      aria-label="Kitle"
      tabIndex={-1}
      className="grid content-start gap-x-10 gap-y-6 rounded-2xl bg-card p-5 outline-none lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] fit:max-h-full fit:self-start fit:overflow-auto"
    >
      <div className="flex min-w-0 flex-col gap-3">
        <h2 className="font-semibold">İsteğin</h2>
        <p className="text-muted-foreground wrap-anywhere">{campaign.prompt}</p>
        <h2 className="font-semibold">Bundan çıkan kitle</h2>
        <AudienceRule />
      </div>
      <div className="flex min-w-0 flex-col gap-6">
        <AudienceBars campaign={campaign} />
        <BlockedAddresses />
      </div>
    </section>
  )
}
