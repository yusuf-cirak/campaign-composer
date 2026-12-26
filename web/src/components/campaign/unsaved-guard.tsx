import { useBlocker } from '@tanstack/react-router'
import { useRef } from 'react'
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

/** Text corrected by hand lives only on this page: leaving it, or closing the tab, asks first. */
export function UnsavedGuard({ unsaved }: { unsaved: boolean }) {
  const stay = useRef<HTMLButtonElement>(null)
  const { status, proceed, reset } = useBlocker({
    shouldBlockFn: () => unsaved,
    enableBeforeUnload: () => unsaved,
    withResolver: true,
  })
  return (
    <AlertDialog
      open={status === 'blocked'}
      onOpenChange={(open) => {
        if (!open) reset?.()
      }}
    >
      <AlertDialogContent initialFocus={stay}>
        <AlertDialogHeader>
          <AlertDialogTitle>Kaydedilmemiş metin silinsin mi?</AlertDialogTitle>
          <AlertDialogDescription>
            Elle düzelttiğin metin kaydedilmedi. Bu sayfadan çıkarsan kaybolur.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel ref={stay}>Sayfada kal</AlertDialogCancel>
          <Button onClick={() => proceed?.()}>Sil ve çık</Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
