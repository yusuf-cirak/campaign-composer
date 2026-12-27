import { http, HttpResponse } from 'msw'
import { sse } from 'msw/sse'
import * as z from 'zod'
import { firstAttemptsDone } from '@/lib/delivery'
import { campaignList, meta } from './fixtures'
import { Change, isExample, respond } from './respond'
import { prepare, type Scenario } from './scenarios'
import type { Step } from './steps'

type StreamEvents = { state: string; draft: string; draft_reset: string; ping: string }
type Message = { id?: string; event: keyof StreamEvents; data: string }
type Client = { send: (message: Message) => void; close: () => void }

const PING_MS = 15_000
const DEMO_ID = 'demo'
const LIST_LENGTH = 50

/** One request that moved the scenario on. Replaying the log rebuilds the server after a reload. */
export const LoggedAction = z.object({
  name: z.enum(['create', 'acknowledge-unsupported', 'retry', 'change', 'other-tab']),
  at: z.number(),
  created: z.object({ id: z.string(), prompt: z.string() }).optional(),
  change: Change.optional(),
})
export type LoggedAction = z.infer<typeof LoggedAction>

type Options = {
  startedAt?: number
  log?: LoggedAction[]
  onAction?: (action: LoggedAction) => void
}

/** Plays a scenario as the pretend backend. Like a real server, it carries on without the page. */
export function playScenario(
  scenario: Scenario,
  { startedAt = Date.now(), log = [], onAction }: Options = {},
) {
  const clients = new Set<Client>()
  let timers: ReturnType<typeof setTimeout>[] = []
  let current: Extract<Step, { do: 'state' }>['state'] | null = null
  let draft: { id: string; run: number; field: string; delta: string }[] = []
  let run = 0
  let refusing = false
  let muted = false
  let answersLost = 0
  let otherTabWrote = false
  let created: { id: string; prompt: string; at: string } | null = null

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
        const { run, field, delta } = step
        const entry = { id: `${run}:${draft.length + 1}`, run, field, delta }
        draft.push(entry)
        broadcast(draftMessage(entry, false))
        break
      }
      case 'reset':
        run = step.run
        draft = []
        broadcast({ event: 'draft_reset', data: resetData() })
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

  const draftMessage = ({ id, ...piece }: (typeof draft)[number], replay: boolean): Message => ({
    id,
    event: 'draft',
    data: JSON.stringify({ ...piece, replay }),
  })
  const resetData = () =>
    JSON.stringify({ run, restarted: current?.generation?.restarted ?? false })
  const snapshot = () =>
    JSON.stringify({
      ...current,
      ...(created && { id: created.id, prompt: created.prompt }),
      server_time: new Date().toISOString(),
    })
  const generating = () => ['queued', 'running'].includes(current?.generation?.status ?? '')

  function play(steps: Step[], from: number) {
    timers.forEach(clearTimeout)
    timers = []
    let at = from
    for (const step of steps) {
      at += step.wait ?? 0
      const delay = at - Date.now()
      if (delay <= 0) apply(step)
      else timers.push(setTimeout(apply, delay, step))
    }
  }

  function perform(action: LoggedAction) {
    if (action.name === 'create' && action.created) {
      created = { ...action.created, at: new Date(action.at).toISOString() }
      draft = []
      run = 0
      const own = scenario.group === 'Hazırlık' ? scenario.steps : prepare
      play((scenario.on?.create ?? own)(), action.at)
      return
    }
    if (action.name === 'other-tab') {
      // Changed without telling the open page yet, as when the request is already on its way.
      otherTabWrote = true
      if (current) current = { ...current, ...scenario.otherTab, version: current.version + 1 }
      return
    }
    if (action.name === 'change') {
      if (current && action.change) {
        draft = []
        play(respond(current, action.change, action.at), action.at)
      }
      return
    }
    const steps = scenario.on?.[action.name]
    if (steps) play(steps(), action.at)
  }

  play(scenario.steps(), startedAt)
  log.forEach(perform)
  const ping = setInterval(() => broadcast({ event: 'ping', data: '{}' }), PING_MS)

  function act(action: Omit<LoggedAction, 'at'>) {
    const logged = { ...action, at: Date.now() }
    perform(logged)
    onAction?.(logged)
  }

  const badGateway = () => new HttpResponse('<h1>502 Bad Gateway</h1>', { status: 502 })
  const refuse = (status: number, code: string) => HttpResponse.json({ code }, { status })
  const answer = () => HttpResponse.json(JSON.parse(snapshot()))
  const exists = (id: unknown) => id === created?.id || String(id).startsWith(DEMO_ID)

  /** The checks every change to a campaign goes through. Returns the refusal, or null. */
  function refusal(version?: number) {
    if (refusing) return badGateway()
    if (scenario.otherTab && !otherTabWrote) act({ name: 'other-tab' })
    if (version !== undefined && current?.status !== 'ready') {
      const stopped = current?.status === 'rejected' || current?.status === 'failed'
      return refuse(409, stopped ? 'not_editable' : 'already_launched')
    }
    if (generating()) return refuse(409, 'generation_in_progress')
    if (version !== undefined && version !== current?.version) return refuse(409, 'stale_version')
    return null
  }

  const acknowledge = async ({ request }: { request: Request }) => {
    const refused = refusal(Body.parse(await request.json()).version)
    if (refused) return refused
    act({ name: 'acknowledge-unsupported' })
    return answer()
  }

  const retry = async ({ request }: { request: Request }) => {
    const { run: seen } = z.strictObject({ run: z.int() }).parse(await request.json())
    const refused = refusal()
    if (refused) return refused
    if (seen !== current?.generation?.run) return refuse(409, 'stale_version')
    act({ name: 'retry' })
    return answer()
  }

  const Body = z.looseObject({ version: z.int() })
  const change =
    (read: (body: z.output<typeof Body>, params: Record<string, unknown>) => unknown) =>
    async ({ request, params }: { request: Request; params: Record<string, unknown> }) => {
      const { version, ...body } = Body.parse(await request.json())
      const parsed = Change.parse(read({ version, ...body }, params))
      if (parsed.name === 'revise' && !isExample(parsed.part, parsed.instruction))
        return refuse(422, 'test_mode_example_only')
      const refused = refusal(version)
      if (refused) return refused
      act({ name: 'change', change: parsed })
      if (parsed.name === 'launch' && scenario.losesFirstAnswer === 'launch' && answersLost++ === 0)
        return HttpResponse.error()
      return answer()
    }

  /** Cancelling depends on the channel's state, not on the version (spec §6). */
  const cancel = async ({ request, params }: { request: Request; params: Record<string, unknown> }) => {
    z.strictObject({}).parse(await request.json())
    const parsed = Change.parse({ name: 'cancel', channel: params.channel })
    const refused = refusal()
    if (refused) return refused
    const status = current?.channels.find((c) => c.channel === params.channel)?.delivery?.status
    if (status === 'cancelling' || status === 'cancelled') return answer()
    if (status !== 'sending') return refuse(409, 'channel_state_changed')
    act({ name: 'change', change: parsed })
    return answer()
  }

  const handlers = [
    http.get('/api/meta', () => HttpResponse.json(meta)),
    http.get('/api/campaigns', () => {
      if (refusing) return badGateway()
      const list = scenario.list?.() ?? campaignList(5)
      if (created && current) {
        const channels = current.channels
          .filter((c) => c.enabled)
          .map(({ channel, delivery }) => ({ channel, target: delivery?.target ?? null }))
        const { id, prompt, at } = created
        list.push({
          id,
          prompt,
          status: current.status,
          created_at: at,
          channels,
          first_attempts_done: current.status === 'sending' && firstAttemptsDone(current),
        })
        list.sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
      }
      return HttpResponse.json(list.slice(0, LIST_LENGTH))
    }),
    http.post('/api/campaigns', async ({ request }) => {
      if (refusing) return badGateway()
      const { prompt } = z.object({ prompt: z.string() }).parse(await request.json())
      const id = request.headers.get('idempotency-key')
      if (!id) return refuse(400, 'invalid_request')
      if (id === created?.id) return answer()
      if (!meta.example_prompts.some(({ text }) => text === prompt.trim())) {
        return refuse(422, 'test_mode_example_only')
      }
      act({ name: 'create', created: { id, prompt } })
      if (scenario.losesFirstAnswer === 'create' && answersLost++ === 0) return HttpResponse.error()
      return answer()
    }),
    // Any id starting with "demo" exists, so the 404 page can be opened with any other id.
    http.get('/api/campaigns/:id', ({ params }) => {
      if (refusing) return badGateway()
      return exists(params.id) && current ? answer() : refuse(404, 'not_found')
    }),
    http.get('/api/campaigns/:id/events', () => (refusing ? badGateway() : undefined)),
    sse<StreamEvents>('/api/campaigns/:id/events', ({ client, request }) => {
      // A connection opened after "mute" works again: only the old one is stuck.
      muted = false
      clients.add(client)
      request.signal.addEventListener('abort', () => clients.delete(client))
      client.send({ event: 'state', data: snapshot() })
      if (!generating() || run === 0) return
      const last = request.headers.get('last-event-id')
      const known = draft.findIndex((entry) => entry.id === last)
      if (known === -1) client.send({ event: 'draft_reset', data: resetData() })
      for (const entry of draft.slice(known + 1)) client.send(draftMessage(entry, true))
    }),
    http.post('/api/campaigns/:id/acknowledge-unsupported', acknowledge),
    http.post('/api/campaigns/:id/generations/:generationId/retry', retry),
    http.patch(
      '/api/campaigns/:id/content/:channel',
      change(({ version: _, ...content }, { channel }) => ({ name: 'content', channel, content })),
    ),
    http.patch('/api/campaigns/:id/channels', change((body) => ({ name: 'channels', ...body }))),
    http.patch('/api/campaigns/:id/audience', change((body) => ({ name: 'audience', ...body }))),
    http.post(
      '/api/campaigns/:id/audience/revise',
      change((body) => ({ name: 'revise', part: 'audience', ...body })),
    ),
    http.post(
      '/api/campaigns/:id/content/:channel/revise',
      change((body, { channel }) => ({ name: 'revise', part: channel, ...body })),
    ),
    http.post('/api/campaigns/:id/content/generate', change(() => ({ name: 'generate' }))),
    http.post('/api/campaigns/:id/launch', change(() => ({ name: 'launch' }))),
    http.post('/api/campaigns/:id/channels/:channel/cancel', cancel),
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
