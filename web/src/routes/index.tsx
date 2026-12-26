import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import * as z from 'zod'
import { campaignListQuery, campaignQuery, metaQuery } from '@/api/queries'
import { History } from '@/components/home/history'
import { RequestForm } from '@/components/home/request-form'

export const Route = createFileRoute('/')({
  // The id of a campaign whose request fills the box. The request itself stays out of the URL.
  validateSearch: z.object({ from: z.string().optional().catch(undefined) }),
  loaderDeps: ({ search }) => ({ from: search.from }),
  loader: async ({ context: { queryClient }, deps: { from } }) => {
    const [source] = await Promise.all([
      from
        ? queryClient.query({ ...campaignQuery(from), staleTime: 'static' }).catch(() => null)
        : null,
      queryClient.query({ ...metaQuery, staleTime: 'static' }),
      queryClient.query({ ...campaignListQuery, staleTime: 'static' }),
    ])
    return { prompt: source?.prompt ?? '' }
  },
  component: Home,
})

function Home() {
  const { from } = Route.useSearch()
  const { prompt } = Route.useLoaderData()
  const { data: meta } = useSuspenseQuery(metaQuery)
  const { data: campaigns } = useSuspenseQuery(campaignListQuery)
  return (
    <div className="mx-auto grid w-full max-w-310 content-start gap-7 px-4 py-4 pb-8 sm:px-5">
      <title>Kampanyalar</title>
      <RequestForm key={from} examples={meta.example_prompts} initialPrompt={prompt} />
      <History campaigns={campaigns} />
    </div>
  )
}
