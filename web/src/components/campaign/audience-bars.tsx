import type { Campaign } from '@/api/schema'
import { channelNames, formatNumber } from '@/lib/messages'

/** Both channels share one axis: SMS starts at the left, email at the right, so overlap shows. */
export function AudienceBars({ campaign }: { campaign: Campaign }) {
  const people = campaign.audience?.unique_recipients ?? 0
  const active = campaign.channels.filter((c) => c.enabled && c.recipients > 0)
  const both = active.length === 2 ? active.reduce((sum, c) => sum + c.recipients, 0) - people : 0
  return (
    <div className="grid grid-cols-[minmax(4rem,max-content)_minmax(0,1fr)] gap-3">
      <p className="col-span-full font-semibold">{formatNumber(people)} farklı kişi</p>
      {campaign.channels.map(({ channel, enabled, recipients }) => (
        <div key={channel} className="col-span-full grid grid-cols-subgrid items-center">
          <p className="text-sm">
            {channelNames[channel]}
            <b className="block text-xl leading-tight font-semibold">
              {enabled ? formatNumber(recipients) : 'Kapalı'}
            </b>
          </p>
          <div aria-hidden="true" className="flex h-7 overflow-hidden rounded-sm border bg-background">
            <span
              className={channel === 'email' ? 'ml-auto bg-fill' : 'bg-fill'}
              style={{ width: enabled && people ? `${(recipients / people) * 100}%` : 0 }}
            />
          </div>
        </div>
      ))}
      {both > 0 ? (
        <p className="col-span-full text-sm text-muted-foreground">
          {formatNumber(both)} kişi ikisini de alacak.
        </p>
      ) : null}
    </div>
  )
}
