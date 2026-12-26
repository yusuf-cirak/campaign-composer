import { retryGeneration } from '@/api/actions'
import type { Campaign } from '@/api/schema'
import { Button } from '@/components/ui/button'
import { generationError } from '@/lib/messages'
import { ActionError } from './card'
import { Notice } from './notice'
import { useCampaignAction } from './use-campaign-action'

type Props = {
  campaignId: string
  generation: NonNullable<Campaign['generation']>
  title: string
  /** What the failure did not touch. */
  kept: string
}

export function RetryNotice({ campaignId, generation, title, kept }: Props) {
  const retry = useCampaignAction(campaignId, () => retryGeneration(campaignId, generation.id))
  return (
    <Notice tone="error" title={title}>
      <p>
        {generationError(generation.error)} {kept}
      </p>
      <ActionError error={retry.error} />
      <Button variant="outline" disabled={retry.isPending} onClick={() => retry.run()}>
        Tekrar dene
      </Button>
    </Notice>
  )
}
