import { type ErrorComponentProps, useRouter } from '@tanstack/react-router'
import { ContractError } from '@/api/client'
import { PageMessage } from './page-message'
import { Button } from './ui/button'
import { Spinner } from './ui/spinner'

export function PageLoading() {
  return (
    <p role="status" className="mx-auto flex w-full max-w-310 items-center gap-2 px-4 py-4 text-muted-foreground sm:px-5">
      <Spinner aria-hidden="true" role="presentation" />
      Yükleniyor…
    </p>
  )
}

export function LoadError({ error }: ErrorComponentProps) {
  const router = useRouter()
  return (
    <PageMessage
      title="Sayfa açılamadı"
      description={
        error instanceof ContractError
          ? 'Sunucudan beklenmeyen bir yanıt geldi. Sorun sürerse sayfayı yenile.'
          : 'Sunucuya ulaşılamadı. Bağlantını kontrol edip tekrar dene.'
      }
    >
      <Button onClick={() => void router.invalidate()}>Tekrar dene</Button>
    </PageMessage>
  )
}
