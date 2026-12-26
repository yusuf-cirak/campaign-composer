import type { Campaign } from '@/api/schema'
import { FinalText } from '@/components/campaign/message-text'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { enabledChannels } from '@/lib/delivery'
import { channelNames } from '@/lib/messages'

/** What was launched, read only: it cannot change any more (D44). */
export function SentMessages({ campaign }: { campaign: Campaign }) {
  const { audience, prompt } = campaign
  return (
    <Dialog>
      <DialogTrigger render={<Button variant="ghost" size="quiet" className="-mx-2 underline underline-offset-4" />}>
        Giden metinler ve kural
      </DialogTrigger>
      <DialogContent
        showCloseButton={false}
        className="max-h-[calc(100dvh-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] text-base sm:max-w-xl"
      >
        <DialogHeader>
          <DialogTitle className="text-xl font-semibold">Giden metinler ve kural</DialogTitle>
        </DialogHeader>
        <div
          tabIndex={0}
          role="group"
          aria-label="Metinler ve kural"
          className="grid content-start gap-4 overflow-auto overscroll-contain outline-offset-2 focus-visible:outline-2 focus-visible:outline-ring"
        >
          <section className="grid gap-1">
            <h3 className="font-semibold">İsteğin</h3>
            <p className="wrap-anywhere text-muted-foreground">{prompt}</p>
          </section>
          {audience ? (
            <section className="grid gap-1">
              <h3 className="font-semibold">Kitle</h3>
              <p className="wrap-anywhere">{audience.description}</p>
              {audience.unsupported.length > 0 ? (
                <p className="text-sm wrap-anywhere text-muted-foreground">
                  Uygulanmayan koşul: {audience.unsupported.join(', ')}
                </p>
              ) : null}
              {audience.include_blocked ? (
                <p className="text-sm text-muted-foreground">Kapalı adresler de denendi.</p>
              ) : null}
            </section>
          ) : null}
          {enabledChannels(campaign).map((channel) => (
            <section key={channel.channel} className="grid gap-1.5">
              <h3 className="font-semibold">{channelNames[channel.channel]}</h3>
              <FinalText channel={channel} />
            </section>
          ))}
        </div>
        <DialogClose render={<Button variant="outline" className="justify-self-end" />}>
          Kapat
        </DialogClose>
      </DialogContent>
    </Dialog>
  )
}
