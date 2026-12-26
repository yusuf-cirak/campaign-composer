import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { campaignListQuery, metaQuery } from '@/api/queries'
import { Badge } from '@/components/ui/badge'
import { campaignStatusNames } from '@/lib/status-names'

export const Route = createFileRoute('/')({
  loader: async ({ context: { queryClient } }) => {
    await Promise.all([queryClient.query(metaQuery), queryClient.query(campaignListQuery)])
  },
  component: Home,
})

function Home() {
  const { data: meta } = useSuspenseQuery(metaQuery)
  const { data: campaigns } = useSuspenseQuery(campaignListQuery)
  return (
    <div className="flex flex-col gap-6">
      <header className="flex items-center gap-3">
        <h1 className="text-2xl font-semibold">Kampanyalar</h1>
        <Badge variant="outline">{meta.mode === 'test' ? 'Test modu' : 'Canlı mod'}</Badge>
      </header>
      {campaigns.length === 0 ? (
        <p className="text-muted-foreground">Henüz kampanya yok.</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {campaigns.map((campaign) => (
            <li key={campaign.id} className="flex items-center gap-3">
              <Link
                to="/campaigns/$id"
                params={{ id: campaign.id }}
                className="min-w-0 truncate underline"
              >
                {campaign.prompt}
              </Link>
              <span className="ml-auto shrink-0 text-sm text-muted-foreground">
                {campaign.decide_by ? 'Karar bekliyor' : campaignStatusNames[campaign.status]}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
