import { createMemoryHistory, type RouterHistory, RouterProvider } from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll } from 'vitest'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { playScenario } from '@/mocks/server'
import { createAppRouter } from '@/router'
import { server } from './server'

type SentRequest = { method: string; path: string; key: string | null; body: unknown }
/** Every request that changes something, in the order the screen sent them. */
export const sent: SentRequest[] = []
/** The same as "POST /launch", without the campaign's own address. */
export const changes = () =>
  sent.map(({ method, path }) => `${method} ${path.replace('/api/campaigns/demo', '')}`)

let stop = () => {}

beforeAll(() => {
  server.events.on('request:start', ({ request }) => {
    if (request.method === 'GET') return
    const entry: SentRequest = {
      method: request.method,
      path: new URL(request.url).pathname,
      key: request.headers.get('idempotency-key'),
      body: null,
    }
    sent.push(entry)
    void request
      .clone()
      .json()
      .then((body: unknown) => {
        entry.body = body
      })
  })
})
afterEach(() => {
  stopScenario()
  sent.length = 0
})

export function stopScenario() {
  stop()
  stop = () => {}
}

export function play(scenario: ScenarioName, startedAt?: number) {
  stopScenario()
  const played = playScenario(scenarios[scenario], { startedAt })
  stop = played.stop
  server.use(...played.handlers)
}

export function showApp(
  path = '/campaigns/demo',
  history: RouterHistory = createMemoryHistory({ initialEntries: [path] }),
) {
  const router = createAppRouter(history)
  const { unmount } = render(<RouterProvider router={router} />)
  return { router, unmount, user: userEvent.setup() }
}

export const button = (name: string | RegExp) => screen.findByRole('button', { name })

/** Looked up anew each time: an open dialog hides the page, and a new step replaces the cards. */
export const card = async (name: 'SMS' | 'Email' | 'Kitle') =>
  within(await screen.findByRole('region', { name }))

export const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))
