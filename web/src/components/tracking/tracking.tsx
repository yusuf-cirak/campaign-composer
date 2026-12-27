import { useEffect, useRef } from 'react'
import type { Campaign } from '@/api/schema'
import {
  awaitedText,
  channelStatus,
  enabledChannels,
  isCancelled,
  targetText,
  trackingMilestone,
  trackingTitle,
} from '@/lib/delivery'
import { channelNames } from '@/lib/messages'
import type { Channel } from '@/lib/preparation'
import { cn } from '@/lib/utils'
import { channelIcons, DeliveryCard } from './delivery-card'
import { SentMessages } from './sent-messages'

export function Tracking({ campaign }: { campaign: Campaign }) {
  const heading = useRef<HTMLHeadingElement>(null)
  const cards = useRef<HTMLDivElement>(null)
  const channels = enabledChannels(campaign)
  const awaited = awaitedText(campaign)

  // Launching removes the button that had the focus: the keyboard goes on from the new screen.
  useEffect(() => {
    if (document.activeElement === document.body) heading.current?.focus({ preventScroll: true })
  }, [])

  function jump(channel: Channel['channel']) {
    const card = cards.current?.querySelector<HTMLElement>(
      `[aria-label="${channelNames[channel]}"]`,
    )
    card?.focus({ preventScroll: true })
    card?.scrollIntoView({ block: 'start' })
  }

  return (
    <div className="mx-auto grid w-full max-w-310 content-start gap-3 px-4 pt-1 pb-8 sm:px-5">
      <div>
        <div className="flex flex-wrap items-baseline gap-x-5 gap-y-1">
          <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold outline-none">
            {trackingTitle(campaign)}
          </h1>
          <p>{targetText(campaign)}</p>
          <div className="lg:ml-auto">
            <SentMessages campaign={campaign} />
          </div>
        </div>
        <p className="line-clamp-2 max-w-prose text-sm wrap-anywhere text-muted-foreground">
          {campaign.prompt}
        </p>
      </div>
      <p role="status" className="sr-only">
        {trackingMilestone(campaign)}
      </p>
      {awaited ? (
        <p className="rounded-lg border-[1.5px] border-foreground px-3.5 py-2 text-sm">{awaited}</p>
      ) : null}
      {channels.length > 1 ? (
        <nav
          data-channel-nav
          aria-label="Kanallar"
          className="sticky top-0 z-10 -mx-1 grid grid-cols-2 gap-2 bg-background px-1 py-2 lg:hidden"
        >
          {channels.map((channel) => (
            <ChannelJump key={channel.channel} channel={channel} onJump={() => jump(channel.channel)} />
          ))}
        </nav>
      ) : null}
      <div ref={cards} className={cn('grid items-start gap-4', channels.length > 1 && 'lg:grid-cols-2')}>
        {channels.map((channel) => (
          <DeliveryCard key={channel.channel} campaign={campaign} channel={channel} />
        ))}
      </div>
    </div>
  )
}

/** While the cards are stacked, both channels stay in sight and lead to their card (D51). */
function ChannelJump({ channel, onJump }: { channel: Channel; onJump: () => void }) {
  const Icon = channelIcons[channel.channel]
  return (
    <button
      type="button"
      onClick={onJump}
      className={cn(
        'flex min-h-13 cursor-pointer items-center gap-2 rounded-lg border bg-background px-2.5 py-1.5 text-start leading-tight focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
        isCancelled(channel)
          ? 'border-primary bg-primary text-primary-foreground hover:bg-primary/85'
          : 'hover:bg-card',
      )}
    >
      <Icon aria-hidden="true" className="size-5 shrink-0 max-[22.5rem]:hidden" />
      <span className="min-w-0">
        <b className="block font-semibold">{channelNames[channel.channel]}</b>
        <span className="block text-sm">{channelStatus(channel)}</span>
      </span>
    </button>
  )
}
