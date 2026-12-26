import '@/index.css'
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { http, HttpResponse } from 'msw'
import { setupWorker } from 'msw/browser'
import { sse } from 'msw/sse'
import { afterAll, afterEach, beforeAll, expect, test, vi } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { render } from 'vitest-browser-react'
import type { Campaign } from '@/api/schema'
import { deliveryStatuses, formatDuration, reasonLines } from '@/lib/delivery'
import { campaign, delivery, email, sms } from '@/mocks/fixtures'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { playScenario } from '@/mocks/server'
import { createAppRouter } from '@/router'

const worker = setupWorker()
const changes: string[] = []
let stop = () => {}

beforeAll(async () => {
  await worker.start({ quiet: true })
  worker.events.on('request:start', ({ request }) => {
    if (request.method === 'GET') return
    changes.push(new URL(request.url).pathname.replace('/api/campaigns/demo/channels/', ''))
  })
})
afterEach(async () => {
  stop()
  stop = () => {}
  worker.resetHandlers()
  changes.length = 0
  vi.useRealTimers()
  await page.viewport(1366, 768)
})
afterAll(() => worker.stop())

async function show() {
  const router = createAppRouter(createMemoryHistory({ initialEntries: ['/campaigns/demo'] }))
  const screen = await render(<RouterProvider router={router} />)
  const card = (name: 'SMS' | 'Email') => screen.getByRole('region', { name })
  const dialog = screen.getByRole('alertdialog')
  return { screen, card, dialog }
}

function open(scenario: ScenarioName) {
  const server = playScenario(scenarios[scenario])
  stop = server.stop
  worker.use(...server.handlers)
  return show()
}

/** Serves states by hand. */
function openWith(first: Campaign) {
  let current = first
  const clients = new Set<(state: Campaign) => void>()
  worker.use(
    http.get('/api/campaigns/:id', () => HttpResponse.json(current)),
    http.get('/api/meta', () => new HttpResponse(null, { status: 404 })),
    sse<{ state: string }>('/api/campaigns/:id/events', ({ client }) => {
      const send = (state: Campaign) => client.send({ event: 'state', data: JSON.stringify(state) })
      clients.add(send)
      send(current)
    }),
  )
  const push = (state: Campaign) => {
    current = state
    for (const send of clients) send(state)
  }
  return { push }
}

const pause = (paused_at = '2026-01-01T10:00:00.123456Z') => ({
  by: 'user' as const,
  reason: 'user',
  affected: 0,
  paused_at,
  decide_by: new Date(Date.now() + 3_600_000).toISOString(),
})
const inTime = (state: Campaign, ms: number): Campaign => ({
  ...state,
  server_time: new Date(Date.now() + ms).toISOString(),
})

const readSums = () =>
  [...document.querySelectorAll('section')].map((section) =>
    [...section.querySelectorAll('[data-count]')].reduce(
      (sum, el) => sum + Number(el.textContent?.replaceAll('.', '')),
      0,
    ),
  )

const names = Object.entries(scenarios)
  .filter(([, { group }]) => group === 'Takip')
  .map(([name]) => name as ScenarioName)

test.each(names.flatMap((name) => [1366, 768, 360, 320].map((width) => [name, width] as const)))(
  '%s has no sideways overflow at %i px',
  async (name, width) => {
    await page.viewport(width, 740)
    const { screen } = await open(name)
    await expect.element(screen.getByRole('heading', { level: 1 })).toBeVisible()
    expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(width)
    for (const el of document.querySelectorAll('section, section *')) {
      if (el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).display !== 'inline')
        throw new Error(`${el.tagName} ${el.className} overflows`)
    }
  },
)

test('the numbers add up to the target after every update', async () => {
  const { card } = await open('suruyor')
  await expect.element(card('SMS').getByText('Teslim edildi')).toBeVisible()
  const seen: string[] = []
  const wrong: number[][] = []
  const check = () => {
    const sums = readSums()
    seen.push(document.querySelector('[data-count=delivered]')?.textContent ?? '')
    if (sums.join() !== '3000,5000') wrong.push(sums)
  }
  check()
  const observer = new MutationObserver(check)
  observer.observe(document.body, { subtree: true, childList: true, characterData: true })
  await new Promise((resolve) => setTimeout(resolve, 5_000))
  observer.disconnect()
  expect(wrong).toEqual([])
  expect(new Set(seen).size).toBeGreaterThan(3)
}, 10_000)

test('statuses stay apart without colour', async () => {
  const { card } = await open('suruyor')
  await expect.element(card('SMS').getByText('Teslim edildi')).toBeVisible()
  const list = document.querySelector('section ul')!
  const shapes = [...list.querySelectorAll('svg')].map((svg) => svg.innerHTML)
  const fills = [...list.querySelectorAll('[data-status-fill]')].map((el) => {
    const { backgroundImage, backgroundColor } = getComputedStyle(el)
    return backgroundImage === 'none' ? backgroundColor : backgroundImage
  })
  expect(shapes).toHaveLength(deliveryStatuses.length)
  expect(new Set(shapes).size).toBe(shapes.length)
  expect(new Set(fills).size).toBe(fills.length)
})

test('phone: the stopped channel is in sight and its row leads to the decision', async () => {
  await page.viewport(360, 640)
  const { screen, card } = await open('kullanici-durdurdu')
  const row = screen.getByRole('navigation', { name: 'Kanallar' })
  await expect.element(row.getByRole('button', { name: /SMS Karar bekliyor/ })).toBeInViewport({ ratio: 1 })
  scrollTo(0, document.documentElement.scrollHeight)
  await expect.element(row.getByRole('button', { name: /SMS Karar bekliyor/ })).toBeInViewport({ ratio: 1 })
  await row.getByRole('button', { name: /SMS/ }).click()
  await expect.element(card('SMS').getByRole('button', { name: 'Devam et' })).toBeInViewport({ ratio: 1 })
  await expect.element(card('SMS').getByRole('button', { name: 'Bitir' })).toBeInViewport({ ratio: 1 })
  await expect.element(card('SMS').getByRole('heading', { name: 'SMS' })).toBeInViewport({ ratio: 1 })
  const rowBottom = row.element().getBoundingClientRect().bottom
  expect(card('SMS').element().getBoundingClientRect().top).toBeGreaterThanOrEqual(rowBottom)
})

test('stop, continue and finish ask first and start on cancel', async () => {
  const { screen, card, dialog } = await open('suruyor')
  await card('SMS').getByRole('button', { name: "SMS'i durdur" }).click()
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await userEvent.keyboard('{Enter}')
  await expect.element(dialog).not.toBeInTheDocument()
  await expect.element(card('SMS').getByRole('button', { name: "SMS'i durdur" })).toHaveFocus()
  expect(changes).toEqual([])

  await card('SMS').getByRole('button', { name: "SMS'i durdur" }).click()
  const act = dialog.getByRole('button', { name: 'Durdur' }).element() as HTMLElement
  act.click()
  act.click()
  await expect.element(card('SMS').getByText("SMS'i durdurdun.")).toBeVisible()
  await expect.element(dialog).not.toBeInTheDocument()
  // The button is gone, so the focus stays in the card, on the decision; that asks before it acts.
  await expect.element(card('SMS').getByRole('button', { name: 'Devam et' })).toHaveFocus()
  await expect.element(screen.getByRole('status').getByText(/SMS durduruldu, kararın bekleniyor/)).toBeInTheDocument()

  await card('SMS').getByRole('button', { name: 'Devam et' }).click()
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await dialog.getByRole('button', { name: 'Devam et' }).click()
  await expect.element(card('SMS').getByRole('button', { name: "SMS'i durdur" })).toBeVisible()

  await card('SMS').getByRole('button', { name: "SMS'i durdur" }).click()
  await dialog.getByRole('button', { name: 'Durdur' }).click()
  await card('SMS').getByRole('button', { name: 'Bitir' }).click()
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await dialog.getByRole('button', { name: 'Bitir' }).click()
  await expect.element(card('SMS').getByText('Sen bitirdin'), { timeout: 4_000 }).toBeVisible()
  expect(changes).toEqual(['sms/pause', 'sms/resume', 'sms/pause', 'sms/finish'])
}, 20_000)

test('an expired decision offers no buttons', async () => {
  const { card } = await open('butun-nedenler')
  await expect.element(card('Email').getByText(/Karar süresi doldu, gönderim bitiriliyor/)).toBeVisible()
  await expect.element(card('Email').getByRole('button')).not.toBeInTheDocument()
  await expect.element(card('SMS').getByRole('button', { name: 'Bitir' })).toBeVisible()
})

test('409: the screen shows what another tab did and nothing is repeated', async () => {
  const { card, dialog } = await open('eski-durdurma')
  await card('SMS').getByRole('button', { name: 'Bitir' }).click()
  await dialog.getByRole('button', { name: 'Bitir' }).click()
  await expect.element(card('SMS').getByRole('alert')).toMatchTextContent(/bu arada değişti/)
  await expect.element(card('SMS').getByRole('button', { name: "SMS'i durdur" })).toBeVisible()
  expect(changes).toEqual(['sms/finish'])
})

test('the finish dialog follows the count, and closes when someone else decides', async () => {
  const state = (retry: number, over: object = {}) =>
    campaign('sending', {
      channels: [
        sms({
          delivery: delivery(3_000, { delivered: 1_000 + 88 - retry, awaiting: 0, retry, failed: 1_912 }, {
            status: 'paused',
            pause: pause(),
            ...over,
          }),
        }),
        email({ delivery: delivery(5_000, { delivered: 1_000 }) }),
      ],
    })
  const { push } = openWith(state(9))
  const { card, dialog } = await show()
  await card('SMS').getByRole('button', { name: 'Bitir' }).click()
  await expect.element(dialog).toMatchTextContent(/Kalan 9 kişiye/)
  push(inTime(state(21), 1_000))
  await expect.element(dialog).toMatchTextContent(/Kalan 21 kişiye/)
  push(inTime(state(21, { status: 'sending', pause: null }), 2_000))
  await expect.element(dialog).not.toBeInTheDocument()
  await expect.element(card('SMS').getByRole('alert')).toMatchTextContent(/bu arada değişti/)
  expect(changes).toEqual([])
})

test('paused_at goes back exactly as it came', async () => {
  const bodies: unknown[] = []
  openWith(
    campaign('sending', {
      channels: [sms({ delivery: delivery(3_000, {}, { status: 'paused', pause: pause() }) }), email()],
    }),
  )
  worker.use(
    http.post('/api/campaigns/:id/channels/:channel/resume', async ({ request }) => {
      bodies.push(await request.json())
      return HttpResponse.json({ code: 'channel_state_changed' }, { status: 409 })
    }),
  )
  const { card, dialog } = await show()
  await card('SMS').getByRole('button', { name: 'Devam et' }).click()
  await dialog.getByRole('button', { name: 'Devam et' }).click()
  await expect.element(card('SMS').getByRole('alert')).toBeVisible()
  expect(bodies).toEqual([{ paused_at: '2026-01-01T10:00:00.123456Z' }])
})

test('a lost answer is reported and not repeated', async () => {
  const { card, dialog } = await open('kullanici-durdurdu')
  worker.use(http.post('/api/campaigns/:id/channels/:channel/finish', () => HttpResponse.error()))
  await card('SMS').getByRole('button', { name: 'Bitir' }).click()
  await dialog.getByRole('button', { name: 'Bitir' }).click()
  await expect.element(card('SMS').getByRole('alert')).toMatchTextContent(/yanıt alınamadı/)
  await expect.element(card('SMS').getByRole('button', { name: 'Bitir' })).toBeEnabled()
  expect(changes).toEqual(['sms/finish'])
})

test('a state read before the pause does not undo it on screen', async () => {
  const channels = (status: 'sending' | 'paused') => [
    sms({ delivery: delivery(3_000, {}, { status, pause: status === 'paused' ? pause() : null }) }),
    email({ delivery: delivery(5_000, {}) }),
  ]
  const { push } = openWith(campaign('sending', { channels: channels('sending') }))
  const { screen, card } = await show()
  push(inTime(campaign('sending', { channels: channels('paused') }), 1_000))
  await expect.element(card('SMS').getByRole('button', { name: 'Devam et' })).toBeVisible()
  push(inTime(campaign('sending', { channels: channels('sending') }), 500))
  await new Promise((resolve) => setTimeout(resolve, 300))
  await expect.element(screen.getByRole('heading', { name: 'Karar bekliyor' })).toBeVisible()
})

test('countdowns use the server clock and are right after a hidden tab comes back', async () => {
  const wrongClock = 3 * 3_600_000
  const at = (ms: number) => new Date(Date.now() + wrongClock + ms).toISOString()
  openWith(
    campaign('sending', {
      server_time: at(0),
      channels: [
        sms({
          delivery: delivery(3_000, {}, { wait: { reason: 'rate_limited', until: at(50_500) } }),
        }),
        email({
          delivery: delivery(5_000, {}, { status: 'paused', pause: { ...pause(), decide_by: at(7_320_000) } }),
        }),
      ],
    }),
  )
  const { card } = await show()
  await expect.element(card('SMS')).toMatchTextContent(/(50|51|49) sn sonra SMS kendiliğinden sürer/)
  await expect.element(card('Email')).toMatchTextContent(/2 sa [12] dk içinde karar vermezsen/)
  vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + 30_000 })
  document.dispatchEvent(new Event('visibilitychange'))
  await expect.element(card('SMS'), { timeout: 500 }).toMatchTextContent(/(20|19|18|21) sn sonra/)
  vi.setSystemTime(Date.now() + 60_000)
  await expect.element(card('SMS')).toMatchTextContent(/Birazdan SMS kendiliğinden sürer/)
})

test('a lost connection keeps the numbers with their time', async () => {
  const { screen, card } = await open('502')
  await expect.element(card('SMS').getByText('612')).toBeVisible()
  await expect
    .element(screen.getByText(/Gönderim bu ekrandan bağımsız sürer\. .*\d\d:\d\d:\d\d itibarıyla/), { timeout: 10_000 })
    .toBeVisible()
  await expect.element(card('SMS').getByText('612')).toBeVisible()
}, 15_000)

test('one channel: no row, no empty card, no people count', async () => {
  await page.viewport(360, 640)
  const { screen, card } = await open('tek-kanal')
  await expect.element(card('SMS')).toBeVisible()
  await expect.element(card('Email')).not.toBeInTheDocument()
  await expect.element(screen.getByRole('navigation', { name: 'Kanallar' })).not.toBeInTheDocument()
  await expect.element(screen.getByText('3.000 SMS', { exact: true })).toBeVisible()
})

test('finished with results still coming, and people whose result never came', async () => {
  const { screen, card } = await open('sonuc-bekleyen')
  await expect.element(screen.getByRole('heading', { name: 'Kampanya tamamlandı' })).toBeVisible()
  await expect.element(screen.getByText(/\d+ email için sonuç bekleniyor/)).toBeVisible()
  await expect.element(card('SMS').getByText(/Çift mesaj gitmesin diye/)).toBeVisible()
})

test('what was sent can be read, and focus returns', async () => {
  const { screen } = await open('suruyor')
  const link = screen.getByRole('button', { name: 'Giden metinler ve kural' })
  await link.click()
  const texts = screen.getByRole('dialog')
  await expect.element(texts.getByText(/RET yaz 1234/)).toBeVisible()
  await expect.element(texts.getByText('Sepetindeki ürünlerde %15 indirim')).toBeInTheDocument()
  await userEvent.keyboard('{Escape}')
  await expect.element(link).toHaveFocus()
})

test('reasons the screen does not know are added up, not lost', () => {
  const lines = reasonLines(
    delivery(100, { failed: 12 }, {
      reasons: [
        { status: 'failed', reason: 'landline', count: 5 },
        { status: 'failed', reason: 'code_from_the_future', count: 4 },
        { status: 'failed', reason: 'constructor', count: 3 },
      ],
    }),
    'failed',
  )
  expect(lines).toEqual([
    { text: 'Sabit hat', count: 5 },
    { text: 'Diğer nedenler', count: 7 },
  ])
  expect([formatDuration(86_040_000), formatDuration(125_000), formatDuration(27_400)]).toEqual([
    '23 sa 54 dk',
    '2 dk 5 sn',
    '28 sn',
  ])
})
