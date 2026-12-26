import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { http, HttpResponse } from 'msw'
import { setupWorker } from 'msw/browser'
import { sse } from 'msw/sse'
import { afterAll, afterEach, beforeAll, expect, test, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { campaignQuery } from '@/api/queries'
import type { Campaign } from '@/api/schema'
import { campaign, delivery, email, generation, sms } from '@/mocks/fixtures'
import type { LiveTimings } from './connection'
import { useCampaignLive } from './use-campaign-live'

const EVENTS = '/api/campaigns/:id/events'
const timings: LiveTimings = {
  backoff: [40, 80],
  jitter: 0,
  lostAfter: 100,
  pollAfterFailures: 3,
  pollEvery: 100,
  silence: 5_000,
  hiddenGrace: 100,
}

const worker = setupWorker()
beforeAll(() => worker.start({ quiet: true }))
afterEach(() => {
  worker.resetHandlers()
  vi.restoreAllMocks()
})
afterAll(() => worker.stop())

const withVersion = (version: number) =>
  campaign('sending', { version, channels: [sms({ delivery: delivery(3_000, {}) }), email()] })
const api = (version: number) =>
  http.get('/api/campaigns/:id', () => HttpResponse.json(withVersion(version)))
const badGateway = () => new HttpResponse('Bad Gateway', { status: 502 })

type Events = { state: string; draft: string; draft_reset: string }
const send = (value: unknown) => ({ event: 'state' as const, data: JSON.stringify(value) })
const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

function Probe({ timings }: { timings: LiveTimings }) {
  const { data } = useQuery({ ...campaignQuery('demo'), enabled: false })
  const live = useCampaignLive('demo', timings)
  return (
    <>
      <p data-testid="status">{live.status}</p>
      <p data-testid="version">{data?.version}</p>
      <p data-testid="broken">{String(live.contractBroken)}</p>
      <p data-testid="draft">{JSON.stringify(live.draft)}</p>
    </>
  )
}

async function start(over: Partial<LiveTimings> = {}) {
  const client = new QueryClient()
  const used = { ...timings, ...over }
  const screen = await render(
    <QueryClientProvider client={client}>
      <Probe timings={used} />
    </QueryClientProvider>,
  )
  const shows = (id: string, text: string) =>
    expect.element(screen.getByTestId(id), { timeout: 6_000 }).toHaveTextContent(text)
  return { client, screen, shows }
}

function hideTab(hidden: boolean) {
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(hidden)
  document.dispatchEvent(new Event('visibilitychange'))
}

test('reconnects by itself after a 502, where the browser gives up', async () => {
  let attempts = 0
  worker.use(
    http.get(EVENTS, () => (++attempts <= 2 ? badGateway() : undefined)),
    sse<Events>(EVENTS, ({ client }) => client.send(send(withVersion(7)))),
  )
  const { shows } = await start()
  await shows('status', 'live')
  await shows('version', '7')
  expect(attempts).toBe(3)
})

test('reads the API after three failures and returns to the stream', async () => {
  let refuse = true
  let attempts = 0
  let polledAt = 0
  worker.use(
    http.get('/api/campaigns/:id', () => {
      polledAt ||= attempts
      return HttpResponse.json(withVersion(5))
    }),
    http.get(EVENTS, () => {
      attempts++
      return refuse ? badGateway() : undefined
    }),
    sse<Events>(EVENTS, ({ client }) => client.send(send(withVersion(6)))),
  )
  const { shows } = await start()
  await shows('version', '5')
  await shows('status', 'lost')
  expect(polledAt).toBe(3)
  refuse = false
  await shows('version', '6')
  await shows('status', 'live')
})

test('stops trying when the API says 404', async () => {
  let attempts = 0
  worker.use(
    http.get('/api/campaigns/:id', () => HttpResponse.json({ code: 'not_found' }, { status: 404 })),
    http.get(EVENTS, () => {
      attempts++
      return badGateway()
    }),
  )
  const { shows } = await start()
  await shows('status', 'gone')
  const before = attempts
  await sleep(300)
  expect(attempts).toBe(before)
})

test('replaces a connection that went silent', async () => {
  let connections = 0
  worker.use(
    sse<Events>(EVENTS, ({ client }) => client.send(send(withVersion(++connections)))),
  )
  const { shows } = await start({ silence: 400 })
  await shows('version', '1')
  await shows('version', '2')
})

test('closes in a hidden tab and opens again when visible', async () => {
  let connections = 0
  worker.use(
    sse<Events>(EVENTS, ({ client }) => client.send(send(withVersion(++connections)))),
  )
  const { shows } = await start()
  await shows('status', 'live')
  hideTab(true)
  await shows('status', 'paused')
  await sleep(300)
  expect(connections).toBe(1)
  hideTab(false)
  await shows('version', '2')
})

test('an older API answer never replaces a newer streamed state', async () => {
  let push: (state: Campaign) => void = () => {}
  let answered = false
  worker.use(
    http.get('/api/campaigns/:id', async () => {
      await sleep(400)
      answered = true
      return HttpResponse.json(withVersion(1))
    }),
    sse<Events>(EVENTS, ({ client }) => {
      push = (state) => client.send(send(state))
      push(withVersion(2))
    }),
  )
  const { client, shows } = await start()
  await shows('version', '2')
  client.refetchQueries({ queryKey: campaignQuery('demo').queryKey }).catch(() => {})
  void client.query({ ...campaignQuery('demo'), staleTime: 0 }).catch(() => {})
  await sleep(100)
  expect(client.isFetching()).toBe(1)
  push(withVersion(3))
  await shows('version', '3')
  await vi.waitFor(() => expect(answered).toBe(true), 2_000)
  await sleep(100)
  await shows('version', '3')
})

test('keeps the last good state when a message breaks the contract', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  let push: (state: unknown) => void = () => {}
  worker.use(
    sse<Events>(EVENTS, ({ client }) => {
      push = (state) => client.send(send(state))
      push(withVersion(4))
    }),
  )
  const { shows } = await start()
  await shows('version', '4')
  push({ ...withVersion(5), channels: [{ channel: 'sms' }] })
  await shows('broken', 'true')
  await shows('version', '4')
  push(withVersion(6))
  await shows('broken', 'false')
  await shows('version', '6')
})

// Last-Event-ID never reaches MSW's service worker, so the server's half of resuming is tested
// with the real backend (D53). Here the pretend server decides by connection count.
test.each([
  { name: 'only the missing pieces', resend: ['1:2'] },
  { name: 'the whole draft after a reset', resend: ['reset', '1:1', '1:2'] },
])('a reconnect that brings $name shows the text once', async ({ resend }) => {
  const pieces: Record<string, string> = { '1:1': 'Mer', '1:2': 'haba' }
  const writing = campaign('ready', { generation: generation('content', { status: 'running' }) })
  let connections = 0
  let finish: () => void = () => {}
  worker.use(
    sse<Events>(EVENTS, ({ client }) => {
      connections++
      client.send(send(writing))
      for (const id of connections === 1 ? ['reset', '1:1'] : resend) {
        if (id === 'reset') client.send({ event: 'draft_reset', data: '{"run":1}' })
        else {
          const data = JSON.stringify({ run: 1, field: 'sms.text', delta: pieces[id], replay: false })
          client.send({ id, event: 'draft', data })
        }
      }
      if (connections === 1) setTimeout(() => client.close(), 50)
      finish = () => client.send(send(campaign('ready')))
    }),
  )
  const { shows } = await start({ lostAfter: 5_000 })
  await shows('draft', '{"run":1,"fields":{"sms.text":"Merhaba"},"replayed":0}')
  expect(connections).toBe(2)
  finish()
  await shows('draft', 'null')
}, 10_000)

test('does not stay connected to a finished campaign', async () => {
  let connections = 0
  worker.use(
    api(1),
    sse<Events>(EVENTS, ({ client }) => {
      connections++
      client.send(send(campaign('rejected')))
      setTimeout(() => client.close(), 50)
    }),
  )
  const { shows } = await start()
  await shows('status', 'final')
  await sleep(300)
  expect(connections).toBe(1)
})
