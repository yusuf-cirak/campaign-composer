import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { sse } from 'msw/sse'
import { afterEach, expect, test, vi } from 'vitest'
import type { Campaign } from '@/api/schema'
import { deliveryStatuses, formatDuration, reasonLines } from '@/lib/delivery'
import { campaign, delivery, email, sms } from '@/mocks/fixtures'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { button, card, changes, play, sent, showApp, sleep } from '@/test/app'
import { server } from '@/test/server'

afterEach(() => {
  vi.useRealTimers()
})

function open(scenario: ScenarioName) {
  play(scenario)
  return showApp()
}

const findDialog = async () => within(await screen.findByRole('alertdialog'))
/** The dialog is open and Enter would cancel it. */
async function dialogOnCancel() {
  const dialog = await findDialog()
  await waitFor(() => expect(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus())
  return dialog
}
const dialogGone = () =>
  waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

/** Serves states by hand. */
function openWith(first: Campaign) {
  let current = first
  const clients = new Set<(state: Campaign) => void>()
  server.use(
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

test.each(names)('%s opens', async (name) => {
  open(name)
  expect(await screen.findByRole('heading', { level: 1 })).toBeVisible()
})

test('the numbers add up to the target after every update', async () => {
  open('suruyor')
  await (await card('SMS')).findByText('Teslim edildi')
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
  await sleep(5_000)
  observer.disconnect()
  expect(wrong).toEqual([])
  expect(new Set(seen).size).toBeGreaterThan(3)
})

test('every status has its own shape', async () => {
  open('suruyor')
  await (await card('SMS')).findByText('Teslim edildi')
  const list = document.querySelector('section ul')!
  const shapes = [...list.querySelectorAll('svg')].map((svg) => svg.innerHTML)
  expect(shapes).toHaveLength(deliveryStatuses.length)
  expect(new Set(shapes).size).toBe(shapes.length)
})

test('the row of channels names the stopped one and leads to its card', async () => {
  const { user } = open('kullanici-durdurdu')
  const row = within(await screen.findByRole('navigation', { name: 'Kanallar' }))
  await user.click(row.getByRole('button', { name: /SMS\s*Karar bekliyor/ }))
  expect(screen.getByRole('region', { name: 'SMS' })).toHaveFocus()
})

test('stop, continue and finish ask first and start on cancel', async () => {
  const { user } = open('suruyor')
  const sms = await card('SMS')
  const click = async (name: string) => user.click(await button(name))
  await click("SMS'i durdur")
  await dialogOnCancel()
  await user.keyboard('{Enter}')
  await dialogGone()
  await waitFor(() => expect(sms.getByRole('button', { name: "SMS'i durdur" })).toHaveFocus())
  expect(changes()).toEqual([])

  await click("SMS'i durdur")
  const act = await button('Durdur')
  act.click()
  act.click()
  await sms.findByText("SMS'i durdurdun.")
  await dialogGone()
  // The button is gone, but the keyboard goes on from the same card.
  await waitFor(() =>
    expect(screen.getByRole('region', { name: 'SMS' })).toContainElement(
      document.activeElement as HTMLElement,
    ),
  )
  expect(screen.getByText(/SMS durduruldu, kararın bekleniyor/)).toBeInTheDocument()

  await click('Devam et')
  await user.click((await dialogOnCancel()).getByRole('button', { name: 'Devam et' }))
  await dialogGone()

  await click("SMS'i durdur")
  await click('Durdur')
  await dialogGone()
  await click('Bitir')
  await user.click((await dialogOnCancel()).getByRole('button', { name: 'Bitir' }))
  await sms.findByText('Sen bitirdin')
  expect(changes()).toEqual(['pause', 'resume', 'pause', 'finish'].map((a) => `POST /channels/sms/${a}`))
})

test('an expired decision offers no buttons', async () => {
  open('butun-nedenler')
  const mail = await card('Email')
  expect(mail.getByText(/Karar süresi doldu, gönderim bitiriliyor/)).toBeVisible()
  expect(mail.queryByRole('button')).not.toBeInTheDocument()
  expect((await card('SMS')).getByRole('button', { name: 'Bitir' })).toBeVisible()
})

test('409: the screen shows what another tab did and nothing is repeated', async () => {
  const { user } = open('eski-durdurma')
  await user.click(await button('Bitir'))
  await user.click((await findDialog()).getByRole('button', { name: 'Bitir' }))
  const sms = await card('SMS')
  expect(await sms.findByRole('alert')).toHaveTextContent(/bu arada değişti/)
  expect(sms.getByRole('button', { name: "SMS'i durdur" })).toBeVisible()
  expect(changes()).toEqual(['POST /channels/sms/finish'])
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
  const { user } = showApp()
  await user.click(await button('Bitir'))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent(/Kalan 9 kişiye/)
  push(inTime(state(21), 1_000))
  await waitFor(() => expect(dialog).toHaveTextContent(/Kalan 21 kişiye/))
  push(inTime(state(21, { status: 'sending', pause: null }), 2_000))
  await dialogGone()
  expect(await (await card('SMS')).findByRole('alert')).toHaveTextContent(/bu arada değişti/)
  expect(changes()).toEqual([])
})

test('paused_at goes back exactly as it came', async () => {
  openWith(
    campaign('sending', {
      channels: [sms({ delivery: delivery(3_000, {}, { status: 'paused', pause: pause() }) }), email()],
    }),
  )
  server.use(
    http.post('/api/campaigns/:id/channels/:channel/resume', () =>
      HttpResponse.json({ code: 'channel_state_changed' }, { status: 409 }),
    ),
  )
  const { user } = showApp()
  await user.click(await button('Devam et'))
  await user.click((await findDialog()).getByRole('button', { name: 'Devam et' }))
  await (await card('SMS')).findByRole('alert')
  expect(sent.map(({ body }) => body)).toEqual([{ paused_at: '2026-01-01T10:00:00.123456Z' }])
})

test('a lost answer is reported and not repeated', async () => {
  const { user } = open('kullanici-durdurdu')
  server.use(http.post('/api/campaigns/:id/channels/:channel/finish', () => HttpResponse.error()))
  await user.click(await button('Bitir'))
  await user.click((await findDialog()).getByRole('button', { name: 'Bitir' }))
  const sms = await card('SMS')
  expect(await sms.findByRole('alert')).toHaveTextContent(/yanıt alınamadı/)
  expect(sms.getByRole('button', { name: 'Bitir' })).toBeEnabled()
  expect(changes()).toEqual(['POST /channels/sms/finish'])
})

test('a state read before the pause does not undo it on screen', async () => {
  const channels = (status: 'sending' | 'paused') => [
    sms({ delivery: delivery(3_000, {}, { status, pause: status === 'paused' ? pause() : null }) }),
    email({ delivery: delivery(5_000, {}) }),
  ]
  const { push } = openWith(campaign('sending', { channels: channels('sending') }))
  showApp()
  await screen.findByRole('heading', { name: 'Gönderiliyor' })
  push(inTime(campaign('sending', { channels: channels('paused') }), 1_000))
  await screen.findByRole('heading', { name: 'Karar bekliyor' })
  push(inTime(campaign('sending', { channels: channels('sending') }), 500))
  await sleep(300)
  expect(screen.getByRole('heading', { name: 'Karar bekliyor' })).toBeVisible()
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
  showApp()
  const smsCard = await screen.findByRole('region', { name: 'SMS' })
  expect(smsCard).toHaveTextContent(/(50|51|49) sn sonra SMS kendiliğinden sürer/)
  expect(screen.getByRole('region', { name: 'Email' })).toHaveTextContent(
    /2 sa [12] dk içinde karar vermezsen/,
  )
  vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + 30_000 })
  document.dispatchEvent(new Event('visibilitychange'))
  await waitFor(() => expect(smsCard).toHaveTextContent(/(20|19|18|21) sn sonra/), { timeout: 500 })
  vi.setSystemTime(Date.now() + 60_000)
  await waitFor(() => expect(smsCard).toHaveTextContent(/Birazdan SMS kendiliğinden sürer/))
})

test('a lost connection keeps the numbers with their time', async () => {
  open('502')
  const sms = await card('SMS')
  expect(sms.getByText('612')).toBeVisible()
  await screen.findByText(
    /Gönderim bu ekrandan bağımsız sürer\. .*\d\d:\d\d:\d\d itibarıyla/,
    {},
    { timeout: 10_000 },
  )
  expect(sms.getByText('612')).toBeVisible()
})

test('one channel: no row, no empty card, no people count', async () => {
  open('tek-kanal')
  await card('SMS')
  expect(screen.queryByRole('region', { name: 'Email' })).not.toBeInTheDocument()
  expect(screen.queryByRole('navigation', { name: 'Kanallar' })).not.toBeInTheDocument()
  expect(screen.getByText('3.000 SMS')).toBeVisible()
})

test('finished with results still coming, and people whose result never came', async () => {
  open('sonuc-bekleyen')
  await screen.findByRole('heading', { name: 'Kampanya tamamlandı' })
  expect(screen.getByText(/\d+ email için sonuç bekleniyor/)).toBeVisible()
  expect((await card('SMS')).getByText(/Çift mesaj gitmesin diye/)).toBeVisible()
})

test('what was sent can be read, and focus returns', async () => {
  const { user } = open('suruyor')
  const link = await button('Giden metinler ve kural')
  await user.click(link)
  const texts = within(await screen.findByRole('dialog'))
  expect(texts.getByText(/RET yaz 1234/)).toBeVisible()
  expect(texts.getByText('Sepetindeki ürünlerde %15 indirim')).toBeInTheDocument()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(link).toHaveFocus())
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
