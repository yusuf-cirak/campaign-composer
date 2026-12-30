import { useRef, useState } from 'react'
import { launch, LaunchUnconfirmed } from '@/api/actions'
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
import { formatNumber, requestError } from '@/lib/messages'
import { launchWarnings, messageCounts } from '@/lib/preparation'
import { Notice } from './notice'
import { usePreparation } from './preparation-context'
import { useCampaignAction } from './use-campaign-action'

function launchError(error: Error): string {
  if (!(error instanceof LaunchUnconfirmed)) return requestError(error)
  return error.status === 'ready'
    ? 'Sunucudan yanıt gelmedi. Kampanya başlamamış görünüyor, yeniden başlatabilirsin.'
    : 'Sunucudan yanıt gelmedi ve gönderimin başlayıp başlamadığı öğrenilemedi. Bağlantı gelince güncel durum görünür.'
}

type Props = { blocked: boolean; describedBy: string }

export function LaunchButton({ blocked, describedBy }: Props) {
  const { campaign } = usePreparation()
  /** The version the open dialog describes. Any change to the campaign needs a new confirmation. */
  const [confirming, setConfirming] = useState<number | null>(null)
  const cancel = useRef<HTMLButtonElement>(null)
  const start = useCampaignAction<number>(campaign.id, (version) => launch(campaign.id, version))

  const warnings = launchWarnings(campaign)
  const outdated = confirming !== null && (confirming !== campaign.version || blocked)
  const open =
    start.isPending || (confirming !== null && !outdated && !start.error && !start.isSuccess)
  let message: string | null = null
  if (start.error) message = launchError(start.error)
  else if (start.isSuccess) message = 'Gönderim başladı. Bağlantı gelince takip ekranı açılır.'
  else if (outdated) message = 'Kampanya bu arada değişti. Güncel hali ekranda, yeniden kontrol et.'

  return (
    <>
      {message && !start.isPending ? (
        <p role="alert" className="order-first basis-full text-sm font-medium text-destructive">
          {message}
        </p>
      ) : null}
      <Button
        className="max-sm:flex-1"
        disabled={blocked || start.isPending || start.isSuccess}
        aria-describedby={describedBy}
        onClick={() => {
          start.reset()
          setConfirming(campaign.version)
        }}
      >
        Gönderimi başlat
      </Button>
      <AlertDialog
        open={open}
        onOpenChange={(next) => {
          if (!next && !start.isPending) setConfirming(null)
        }}
      >
        <AlertDialogContent initialFocus={cancel}>
          <AlertDialogHeader>
            <AlertDialogTitle>{messageCounts(campaign)} gönderilsin mi?</AlertDialogTitle>
            <AlertDialogDescription>
              {formatNumber(campaign.audience?.unique_recipients ?? 0)} farklı kişiye gidecek. Giden
              mesaj geri alınamaz, metin ve kural artık değişmez. Gönderimi istediğin an iptal
              edebilirsin.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {warnings.length > 0 ? (
            <Notice tone="warning" title="Göndermeden önce bil">
              <ul className="grid max-h-[40dvh] list-disc gap-1.5 overflow-auto pl-4 text-sm">
                {warnings.map((warning) => (
                  <li key={warning}>{warning}</li>
                ))}
              </ul>
            </Notice>
          ) : null}
          <AlertDialogFooter>
            <AlertDialogCancel ref={cancel} disabled={start.isPending}>
              Vazgeç
            </AlertDialogCancel>
            <Button
              disabled={start.isPending}
              onClick={() => {
                if (confirming !== null) start.run(confirming)
              }}
            >
              {start.isPending ? 'Başlatılıyor…' : 'Gönder'}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
