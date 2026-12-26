import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { ApiError } from '@/api/client'
import { campaignQuery } from '@/api/queries'
import type { Campaign } from '@/api/schema'
import { Preparation } from '@/components/campaign/preparation'
import { Stopped } from '@/components/campaign/stopped'
import { ConnectionNotice } from '@/components/connection-notice'
import { Tracking } from '@/components/tracking/tracking'
import { PageMessage } from '@/components/page-message'
import { buttonVariants } from '@/components/ui/button'
import { trackingTitle } from '@/lib/delivery'
import { campaignStatusNames } from '@/lib/status-names'
import { ServerClock } from '@/live/server-clock'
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
  const launched = isLaunched(campaign)
  return (
    <ServerClock value={Date.parse(campaign.server_time) - dataUpdatedAt}>
      <title>{launched ? trackingTitle(campaign) : campaignStatusNames[campaign.status]}</title>
      <ConnectionNotice
        lost={live.status === 'lost'}
        contractBroken={live.contractBroken}
        updatedAt={dataUpdatedAt}
        sending={launched && campaign.status !== 'completed'}
      />
      <Screen campaign={campaign} draft={live.draft} />
    </ServerClock>
  )
}

const isLaunched = ({ status }: Campaign) =>
  status === 'queued' || status === 'sending' || status === 'completed'

function Screen({ campaign, draft }: { campaign: Campaign; draft: CampaignDraft | null }) {
  switch (campaign.status) {
    case 'generating':
    case 'ready':
      return <Preparation campaign={campaign} draft={draft} />
    case 'rejected':
    case 'failed':
      return <Stopped campaign={campaign} />
    case 'queued':
    case 'sending':
    case 'completed':
      return <Tracking campaign={campaign} />
  }
}
