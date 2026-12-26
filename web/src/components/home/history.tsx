import { Link } from '@tanstack/react-router'
import type { CampaignList } from '@/api/schema'
import { channelNames, formatDate, formatNumber } from '@/lib/messages'
import { campaignStatusNames } from '@/lib/status-names'

const describeChannels = (channels: CampaignList[number]['channels']) =>
  channels
    .map(({ channel, target }) =>
      target === null ? channelNames[channel] : `${channelNames[channel]} ${formatNumber(target)}`,
    )
    .join(', ')

/** The server already puts campaigns that wait for a decision first. */
export function History({ campaigns }: { campaigns: CampaignList }) {
  return (
    <section aria-labelledby="history-title">
      <h2 id="history-title" className="text-lg font-semibold">
        Geçmiş kampanyalar
      </h2>
      {campaigns.length === 0 ? (
        <p className="mt-2 border-t py-3 text-muted-foreground">
          Henüz kampanyan yok. Hazırladığın kampanyalar burada durur.
        </p>
      ) : (
        <ul className="mt-2">
          {campaigns.map(({ id, prompt, status, created_at, channels, decide_by }) => (
            <li
              key={id}
              className="relative grid grid-cols-[1fr_auto] items-baseline gap-x-5 gap-y-1 border-t py-3 hover:bg-card md:grid-cols-[8.5rem_minmax(0,1fr)_12.5rem_8.5rem]"
            >
              <b className="font-semibold">
                {decide_by ? 'Karar bekliyor' : campaignStatusNames[status]}
              </b>
              <Link
                to="/campaigns/$id"
                params={{ id }}
                className="col-span-full row-start-2 line-clamp-2 wrap-anywhere after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-ring md:col-span-1 md:row-start-1 md:col-start-2"
              >
                {prompt}
              </Link>
              <span className="col-span-full row-start-3 text-sm text-muted-foreground md:col-span-1 md:col-start-3 md:row-start-1">
                {describeChannels(channels)}
              </span>
              <time dateTime={created_at} className="text-sm text-muted-foreground md:col-start-4 md:row-start-1">
                {formatDate(created_at)}
              </time>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
