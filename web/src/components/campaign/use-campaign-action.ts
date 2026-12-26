import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef } from 'react'
import { campaignQuery } from '@/api/queries'

/**
 * Sends one change, then reads the campaign again. The answer's body is not used: the stream may
 * already have shown something newer, and the cache writer knows how to order the two.
 * `onDone` runs after a successful change is on screen.
 */
export function useCampaignAction<V = void>(
  id: string,
  send: (value: V) => Promise<unknown>,
  onDone?: () => void,
) {
  const client = useQueryClient()
  const sending = useRef(false)
  const { mutate, error, isPending, isSuccess, variables, reset } = useMutation({
    mutationFn: send,
    // A change must never wait for the network and go out later, when the marketer has moved on.
    networkMode: 'always',
    async onSettled(_, failure) {
      await client.refetchQueries({ queryKey: campaignQuery(id).queryKey })
      sending.current = false
      if (!failure) onDone?.()
    },
  })
  /** A second click can arrive before the disabled button is on screen. */
  function run(value: V) {
    if (sending.current) return
    sending.current = true
    mutate(value)
  }
  return { run, error, isPending, isSuccess, variables, reset }
}
