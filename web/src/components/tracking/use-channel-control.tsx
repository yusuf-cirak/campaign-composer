import { useRef, useState } from 'react'
import { decidePause, pauseChannel } from '@/api/actions'
import type { Campaign } from '@/api/schema'
import { useCampaignAction } from '@/components/campaign/use-campaign-action'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { type Delivery, remaining } from '@/lib/delivery'
import { answerLost, channelNames, formatNumber, requestError } from '@/lib/messages'
import type { Channel, ChannelName } from '@/lib/preparation'

export type Control = 'pause' | 'resume' | 'finish'
/** What the marketer saw when the dialog opened. Any other channel state needs a new question. */
type Asked = { control: Control; state: string }

const stateOf = (delivery: Delivery | null) =>
  `${delivery?.status}:${delivery?.pause?.paused_at ?? ''}`

const labels: Record<Control, { act: string; busy: string; done: string }> = {
  pause: { act: 'Durdur', busy: 'Durduruluyor…', done: 'durduruldu' },
  resume: { act: 'Devam et', busy: 'Sürdürülüyor…', done: 'gönderimi sürüyor' },
  finish: { act: 'Bitir', busy: 'Bitiriliyor…', done: 'gönderimi bitiriliyor' },
}

function question(control: Control, name: ChannelName, delivery: Delivery) {
  const channel = channelNames[name]
  const people = formatNumber(remaining(delivery))
  switch (control) {
    case 'pause':
      return {
        title: `${channel} gönderimi durdurulsun mu?`,
        text: 'Yola çıkan mesajlar geri alınamaz. Kalanlar kararını bekler.',
      }
    case 'resume':
      return {
        title: `${channel} gönderimi sürsün mü?`,
        text: `Bekleyen ${people} kişiye aynı metin gönderilecek.`,
      }
    case 'finish':
      return {
        title: `${channel} gönderimi bitirilsin mi?`,
        text: `Kalan ${people} kişiye ${channel} gönderilmeyecek. Bu karar geri alınamaz.`,
      }
  }
}

/** Stop, continue and finish of one channel: each asks first and is sent at most once per question. */
export function useChannelControl(campaign: Campaign, { channel: name, delivery }: Channel) {
  const [asked, setAsked] = useState<Asked | null>(null)
  const cancel = useRef<HTMLButtonElement>(null)
  const trigger = useRef<HTMLElement | null>(null)
  const card = useRef<HTMLElement>(null)
  const action = useCampaignAction<Control>(campaign.id, (control) => {
    const pausedAt = delivery?.pause?.paused_at
    if (control === 'pause') return pauseChannel(campaign.id, name)
    if (!pausedAt) return Promise.reject(new Error('The channel is not paused'))
    return decidePause(campaign.id, name, control, pausedAt)
  })

  const changed = asked !== null && asked.state !== stateOf(delivery)
  const open = action.isPending || (!!asked && !changed && !action.error && !action.isSuccess)

  let message: { text: string; failed: boolean } | null = null
  if (asked && !action.isPending) {
    if (action.error) {
      // The answer was lost but the screen already shows the channel in its new state.
      const happened = changed && answerLost(action.error)
      if (!happened) message = { text: requestError(action.error), failed: true }
    } else if (action.isSuccess) {
      if (!changed)
        message = {
          text: `${channelNames[name]} ${labels[asked.control].done}. Bağlantı gelince ekran güncellenir.`,
          failed: false,
        }
    } else if (changed) {
      message = {
        text: `${channelNames[name]} gönderimi bu arada değişti. Güncel hali ekranda.`,
        failed: true,
      }
    }
  }

  function ask(control: Control) {
    trigger.current = document.activeElement as HTMLElement | null
    action.reset()
    setAsked({ control, state: stateOf(delivery) })
  }

  const text = asked && delivery ? question(asked.control, name, delivery) : null
  const dialog = (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !action.isPending) setAsked(null)
      }}
    >
      <AlertDialogContent
        initialFocus={cancel}
        // The button that opened the dialog goes with the channel's old state. It can still be in the
        // page at this moment, so whether it is there says nothing.
        finalFocus={() => (changed || action.isSuccess ? card.current : trigger.current)}
      >
        <AlertDialogHeader>
          <AlertDialogTitle>{text?.title}</AlertDialogTitle>
          <AlertDialogDescription>{text?.text}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel ref={cancel} disabled={action.isPending}>
            Vazgeç
          </AlertDialogCancel>
          <Button
            disabled={action.isPending}
            onClick={() => {
              if (asked) action.run(asked.control)
            }}
          >
            {asked ? labels[asked.control][action.isPending ? 'busy' : 'act'] : null}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )

  return {
    ask,
    card,
    dialog,
    message,
    /** Sent, but the screen still shows the old state: a second request would only get a 409. */
    disabled: action.isPending || (action.isSuccess && !changed),
  }
}
