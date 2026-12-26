import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { ApiError } from '@/api/client'
import { campaignQuery } from '@/api/queries'
import type { Campaign } from '@/api/schema'
import { LiveWriting } from '@/components/campaign/live-writing'
import { Stopped } from '@/components/campaign/stopped'
import { ConnectionNotice } from '@/components/connection-notice'
import { PageMessage } from '@/components/page-message'
import { buttonVariants } from '@/components/ui/button'
import { campaignStatusNames } from '@/lib/status-names'
import { type CampaignDraft, useCampaignLive } from '@/live/use-campaign-live'

export const Route = createFileRoute('/campaigns/$id')({
  loader: async ({ context: { queryClient }, params }) => {
    try {
      await queryClient.query({ ...campaignQuery(params.id), staleTime: 'static' })
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) throw notFound()
      throw error
    }
  },
  component: CampaignPage,
  notFoundComponent: CampaignNotFound,
})

function CampaignNotFound() {
  return (
    <PageMessage
      title="Kampanya bulunamadı"
      description="Bu kampanya yok veya başka bir tarayıcıda oluşturulmuş."
    >
      <Link to="/" className={buttonVariants()}>
        Kampanyalara dön
      </Link>
    </PageMessage>
  )
}

function CampaignPage() {
  const { id } = Route.useParams()
  // The failed background read is reported by the notice; the last good data stays on screen.
  const { data: campaign, dataUpdatedAt } = useQuery({ ...campaignQuery(id), throwOnError: false })
  const live = useCampaignLive(id)

  if (live.status === 'gone') return <CampaignNotFound />
  if (!campaign) return null
  return (
    <>
      <title>{campaignStatusNames[campaign.status]}</title>
      <ConnectionNotice
        lost={live.status === 'lost'}
        contractBroken={live.contractBroken}
        updatedAt={dataUpdatedAt}
      />
      <Screen campaign={campaign} draft={live.draft} />
    </>
  )
}

function Screen({ campaign, draft }: { campaign: Campaign; draft: CampaignDraft | null }) {
  switch (campaign.status) {
    case 'generating':
    case 'ready':
      return <LiveWriting campaign={campaign} draft={draft} />
    case 'rejected':
    case 'failed':
      return <Stopped campaign={campaign} />
    default:
      return (
        <PageMessage title={campaignStatusNames[campaign.status]} description={campaign.prompt} />
      )
  }
}
