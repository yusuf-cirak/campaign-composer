import { http, HttpResponse } from 'msw'
import { sse } from 'msw/sse'
import { campaignList, meta } from './fixtures'
import type { Scenario, Step } from './scenarios'

type StreamEvents = { state: string; draft: string; draft_reset: string; ping: string }
type Message = { id?: string; event: keyof StreamEvents; data: string }
type Client = { send: (message: Message) => void; close: () => void }

const PING_MS = 15_000

/**
 * Plays a scenario as the pretend backend. `startedAt` lets a page reload rejoin the same
 * timeline, the way a real server would carry on without the page.
 */
export function playScenario(scenario: Scenario, startedAt = Date.now()) {
  const clients = new Set<Client>()
  const timers: ReturnType<typeof setTimeout>[] = []
  let current: Extract<Step, { do: 'state' }>['state'] | null = null
  let draft: { id: string; run: number; data: string }[] = []
  let run = 0
  let refusing = false
  let muted = false

  const broadcast = (message: Message) => {
    if (!muted) for (const client of clients) client.send(message)
  }

  function closeAll() {
    for (const client of clients) client.close()
    clients.clear()
  }

  function apply(step: Step) {
    switch (step.do) {
      case 'state':
        current = step.state
        broadcast({ event: 'state', data: snapshot() })
        break
      case 'draft': {
        const { field, delta } = step
        const entry = {
          id: `${step.run}:${draft.length + 1}`,
          run: step.run,
          data: JSON.stringify({ run: step.run, field, delta }),
        }
        draft.push(entry)
        broadcast({ id: entry.id, event: 'draft', data: entry.data })
        break
      }
      case 'reset':
        run = step.run
        draft = []
        broadcast({ event: 'draft_reset', data: JSON.stringify({ run }) })
        break
      case 'drop':
        closeAll()
        break
      case 'refuse':
        refusing = true
        closeAll()
        break
      case 'mute':
        muted = true
        break
      case 'recover':
        refusing = false
        muted = false
    }
  }

  const snapshot = () => JSON.stringify({ ...current, server_time: new Date().toISOString() })
  const generating = () => ['queued', 'running'].includes(current?.generation?.status ?? '')

  let at = startedAt
  for (const step of scenario.steps()) {
    at += step.wait ?? 0
    const delay = at - Date.now()
    if (delay <= 0) apply(step)
    else timers.push(setTimeout(apply, delay, step))
  }
  const ping = setInterval(() => broadcast({ event: 'ping', data: '{}' }), PING_MS)

  const badGateway = () => new HttpResponse('<h1>502 Bad Gateway</h1>', { status: 502 })
  const change = () => {
    if (refusing) return badGateway()
    if (scenario.mutationError) {
      const { status, code } = scenario.mutationError
      return HttpResponse.json({ code }, { status })
    }
    return HttpResponse.json(JSON.parse(snapshot()))
  }

  const handlers = [
    http.get('/api/meta', () => HttpResponse.json(meta)),
    http.get('/api/campaigns', () =>
      refusing ? badGateway() : HttpResponse.json(scenario.list?.() ?? campaignList(5)),
    ),
    // Any id starting with "demo" exists, so the 404 page can be opened with any other id.
    http.get('/api/campaigns/:id', ({ params }) => {
      if (refusing) return badGateway()
      if (!String(params.id).startsWith('demo') || !current) {
        return HttpResponse.json({ code: 'not_found' }, { status: 404 })
      }
      return HttpResponse.json(JSON.parse(snapshot()))
    }),
    http.get('/api/campaigns/:id/events', () => (refusing ? badGateway() : undefined)),
    sse<StreamEvents>('/api/campaigns/:id/events', ({ client, request }) => {
      // A connection opened after "mute" works again: only the old one is stuck.
      muted = false
      clients.add(client)
      client.send({ event: 'state', data: snapshot() })
      if (!generating() || run === 0) return
      const last = request.headers.get('last-event-id')
      const known = draft.findIndex((entry) => entry.id === last)
      if (known === -1) client.send({ event: 'draft_reset', data: JSON.stringify({ run }) })
      for (const { id, data } of draft.slice(known + 1)) client.send({ id, event: 'draft', data })
    }),
    http.post('/api/campaigns/*', change),
    http.patch('/api/campaigns/*', change),
  ]

  return {
    handlers,
    stop() {
      timers.forEach(clearTimeout)
      clearInterval(ping)
      closeAll()
    },
  }
}
