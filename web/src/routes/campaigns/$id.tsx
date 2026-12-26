import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, notFound } from '@tanstack/react-router'
import { ApiError } from '@/api/client'
import { campaignQuery } from '@/api/queries'
import { ConnectionNotice } from '@/components/connection-notice'
import { PageMessage } from '@/components/page-message'
import { buttonVariants } from '@/components/ui/button'
import { campaignStatusNames } from '@/lib/status-names'
import { useCampaignLive } from '@/live/use-campaign-live'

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
    <div className="flex flex-col gap-4">
      <ConnectionNotice
        lost={live.status === 'lost'}
        contractBroken={live.contractBroken}
        updatedAt={dataUpdatedAt}
      />
      <h1 className="text-xl font-semibold text-balance">{campaign.prompt}</h1>
      <p>{campaignStatusNames[campaign.status]}</p>
      {live.draft && live.draft.run > 1 ? <p>Yazım yarıda kaldı, baştan yazılıyor</p> : null}
      {live.draft
        ? Object.entries(live.draft.fields).map(([field, text]) => <p key={field}>{text}</p>)
        : null}
    </div>
  )
}
