import { Link } from '@tanstack/react-router'
import { retryGeneration } from '@/api/actions'
import type { Campaign } from '@/api/schema'
import { PageMessage } from '@/components/page-message'
import { Button, buttonVariants } from '@/components/ui/button'
import { generationError, requestError } from '@/lib/messages'
import { useCampaignAction } from './use-campaign-action'

/** Rejected and failed campaigns: what happened, what the marketer wrote, and the next step. */
export function Stopped({ campaign }: { campaign: Campaign }) {
  if (campaign.status === 'rejected') {
    return (
      <PageMessage
        title="Bu istekten kampanya çıkmadı"
        description={campaign.rejection_reason ?? 'İstek bir pazarlama kampanyası değil.'}
      >
        <Prompt text={campaign.prompt} />
        <NewCampaign id={campaign.id}>İsteği düzenle</NewCampaign>
      </PageMessage>
    )
  }
  if (campaign.failure?.stage === 'expansion') {
    return (
      <PageMessage
        title="Gönderim başlatılamadı"
        description="Alıcı listesi hazırlanamadı. Hiç mesaj gitmedi."
      >
        <Prompt text={campaign.prompt} />
        <NewCampaign id={campaign.id}>Bu istekle yeni kampanya</NewCampaign>
      </PageMessage>
    )
  }
  return <RuleFailed campaign={campaign} />
}

function RuleFailed({ campaign }: { campaign: Campaign }) {
  const { id, generation, failure } = campaign
  const retry = useCampaignAction(id, async () => {
    if (generation) await retryGeneration(id, generation.id)
  })
  return (
    <PageMessage
      title="Kitle hazırlanamadı"
      description={`${generationError(failure?.code)} Yazdığın istek duruyor.`}
    >
      <Prompt text={campaign.prompt} />
      {retry.error ? (
        <p role="alert" className="text-destructive">
          {requestError(retry.error)}
        </p>
      ) : null}
      <Button disabled={retry.isPending || !generation} onClick={() => retry.mutate()}>
        Tekrar dene
      </Button>
    </PageMessage>
  )
}

const Prompt = ({ text }: { text: string }) => (
  <blockquote className="w-full rounded-xl bg-card p-4 text-start text-base wrap-anywhere">
    {text}
  </blockquote>
)

function NewCampaign({ id, children }: { id: string; children: string }) {
  return (
    <Link to="/" search={{ from: id }} className={buttonVariants()}>
      {children}
    </Link>
  )
}
