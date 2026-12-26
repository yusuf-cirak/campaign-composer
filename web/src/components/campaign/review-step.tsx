import { channelNames, formatNumber } from '@/lib/messages'
import { launchWarnings, messageCounts } from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { FinalText } from './message-text'
import { Notice } from './notice'
import { usePreparation } from './preparation-context'

export function ReviewStep() {
  const { campaign } = usePreparation()
  const enabled = campaign.channels.filter((c) => c.enabled)
  const warnings = launchWarnings(campaign)
  return (
    <section
      aria-label="Kontrol"
      tabIndex={-1}
      className={cn(
        'grid gap-x-7 gap-y-6 rounded-2xl bg-card p-5 outline-none fit:min-h-0 fit:grid-rows-[minmax(0,1fr)]',
        enabled.length === 2
          ? 'lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.5fr)]'
          : 'lg:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)]',
      )}
    >
      <div className="flex min-w-0 flex-col gap-3 fit:min-h-0 fit:overflow-auto">
        <h2 className="text-2xl leading-tight font-semibold">{messageCounts(campaign)}</h2>
        <p className="font-medium">
          {formatNumber(campaign.audience?.unique_recipients ?? 0)} farklı kişi
        </p>
        <p className="wrap-anywhere">{campaign.audience?.description}</p>
        {warnings.length > 0 ? (
          <Notice tone="warning" title="Göndermeden önce bil">
            <ul className="grid list-disc gap-1.5 pl-4 text-sm">
              {warnings.map((warning) => (
                <li key={warning}>{warning}</li>
              ))}
            </ul>
          </Notice>
        ) : null}
        <p className="text-sm text-muted-foreground">
          Metin ve kural başlattıktan sonra değişmez. Bu arada izni kapanan kişiye mesaj gitmez.
        </p>
      </div>
      {enabled.map((channel) => (
        <div key={channel.channel} className="flex min-w-0 flex-col gap-3 fit:min-h-0 fit:overflow-auto">
          <h2 className="text-lg font-semibold">{channelNames[channel.channel]}</h2>
          <FinalText channel={channel} />
        </div>
      ))}
    </section>
  )
}
