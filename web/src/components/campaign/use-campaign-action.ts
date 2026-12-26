import { useMutation, useQueryClient } from '@tanstack/react-query'
import { campaignQuery } from '@/api/queries'

/**
 * Sends one change, then reads the campaign again. The answer's body is not used: the stream may
 * already have shown something newer, and the cache writer knows how to order the two.
 */
export function useCampaignAction(id: string, send: () => Promise<unknown>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: send,
    onSettled: () => client.refetchQueries({ queryKey: campaignQuery(id).queryKey }),
  })
}
