import { useRef, useState } from 'react'
import { cancelChannel } from '@/api/actions'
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
import { remaining } from '@/lib/delivery'
import { answerLost, channelNames, formatNumber, requestError } from '@/lib/messages'
import type { Channel } from '@/lib/preparation'

/** Cancelling one channel: it asks first and is sent at most once per question. */
export function useCancelChannel(campaign: Campaign, { channel: name, delivery }: Channel) {
  const [asked, setAsked] = useState(false)
  const cancel = useRef<HTMLButtonElement>(null)
  const trigger = useRef<HTMLElement | null>(null)
  const card = useRef<HTMLElement>(null)
  const action = useCampaignAction(campaign.id, () => cancelChannel(campaign.id, name))
  const channel = channelNames[name]

  /** Only a sending channel can be cancelled, so any other state answers the question. */
  const over = delivery?.status !== 'sending'
  const open = action.isPending || (asked && !over && !action.error && !action.isSuccess)

  let message: { text: string; failed: boolean } | null = null
  if (asked && !action.isPending) {
    if (action.error) {
      // The answer was lost but the screen already shows the channel in its new state.
      const happened = over && answerLost(action.error)
      if (!happened) message = { text: requestError(action.error), failed: true }
    } else if (action.isSuccess) {
      if (!over)
        message = {
          text: `${channel} iptal edildi. Bağlantı gelince ekran güncellenir.`,
          failed: false,
        }
    } else if (over) {
      message = {
        text: `${channel} gönderimi bu arada değişti. Güncel hali ekranda.`,
        failed: true,
      }
    }
  }

  function ask() {
    trigger.current = document.activeElement as HTMLElement | null
    action.reset()
    setAsked(true)
  }

  const dialog = (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !action.isPending) setAsked(false)
      }}
    >
      <AlertDialogContent
        initialFocus={cancel}
        // The button that opened the dialog goes with the channel's old state. It can still be in the
        // page at this moment, so whether it is there says nothing.
        finalFocus={() => (over || action.isSuccess ? card.current : trigger.current)}
      >
        <AlertDialogHeader>
          <AlertDialogTitle>{channel} gönderimi iptal edilsin mi?</AlertDialogTitle>
          <AlertDialogDescription>
            Kalan {formatNumber(delivery ? remaining(delivery) : 0)} kişiye {channel} gönderilmeyecek.
            Bu karar geri alınamaz, yola çıkan mesajlar da durdurulamaz.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel ref={cancel} disabled={action.isPending}>
            Vazgeç
          </AlertDialogCancel>
          <Button disabled={action.isPending} onClick={() => action.run()}>
            {action.isPending ? 'İptal ediliyor…' : 'İptal et'}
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
    /** Sent, but the screen still shows the old state. */
    disabled: action.isPending || (action.isSuccess && !over),
  }
}
