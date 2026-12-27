import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { sse } from 'msw/sse'
import { afterEach, expect, test, vi } from 'vitest'
import type { Campaign } from '@/api/schema'
import { ApiError } from '@/api/client'
import { deliveryStatuses, formatDuration, reasonLines } from '@/lib/delivery'
import { generationError, requestError } from '@/lib/messages'
import { campaign, delivery, email, fromNow, sms } from '@/mocks/fixtures'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { button, card, changes, play, showApp, sleep } from '@/test/app'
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

test('the row of channels names the cancelled one and leads to its card', async () => {
  const { user } = open('kullanici-iptal')
  const row = within(await screen.findByRole('navigation', { name: 'Kanallar' }))
  await user.click(row.getByRole('button', { name: /SMS\s*İptal edildi/ }))
  expect(screen.getByRole('region', { name: 'SMS' })).toHaveFocus()
})

test('cancelling asks first, starts on cancel and cannot be taken back', async () => {
  const { user } = open('suruyor')
  const sms = await card('SMS')
  await user.click(await button('İptal et: SMS'))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent(/Kalan [\d.]+ kişiye SMS gönderilmeyecek\. Bu karar geri alınamaz/)
  await dialogOnCancel()
  await user.keyboard('{Enter}')
  await dialogGone()
  await waitFor(() => expect(sms.getByRole('button', { name: 'İptal et: SMS' })).toHaveFocus())
  expect(changes()).toEqual([])

  await user.click(await button('İptal et: SMS'))
  const act = await button('İptal et')
  act.click()
  act.click()
  await sms.findByText('SMS gönderimini iptal ettin.')
  await dialogGone()
  // The button is gone, but the keyboard goes on from the same card.
  await waitFor(() => expect(screen.getByRole('region', { name: 'SMS' })).toHaveFocus())
  expect(screen.getByText('SMS iptal edildi.')).toBeInTheDocument()
  expect(await sms.findByText('İptal edildi')).toBeVisible()
  expect(sms.queryByRole('button')).not.toBeInTheDocument()
  expect((await card('Email')).getByRole('button', { name: 'İptal et: Email' })).toBeVisible()
  expect(changes()).toEqual(['POST /channels/sms/cancel'])
})

test('a cancelled channel says why, offers nothing and has no countdown', async () => {
  const cancelled = (cancel_reason: string) =>
    campaign('sending', {
      channels: [
        sms({
          delivery: delivery(3_000, { skipped: 3_000 }, { status: 'cancelled', cancel_reason }),
        }),
        email({ delivery: delivery(5_000, {}) }),
      ],
    })
  const { push } = openWith(cancelled('user'))
  showApp()
  const text = await card('SMS')
  expect(text.getByText('SMS gönderimini iptal ettin.')).toBeVisible()
  const others = [
    ['content_rejected', /spam filtresi metni herkeste reddetti/],
    ['request_rejected', /gönderim servisi bu metinle gönderimi reddetti/],
    ['reason_from_the_future', /^SMS gönderimi iptal edildi\.$/],
  ] as const
  for (const [i, [reason, why]] of others.entries()) {
    push(inTime(cancelled(reason), (i + 1) * 1_000))
    expect(await text.findByText(why)).toBeVisible()
  }
  expect(text.queryByRole('button')).not.toBeInTheDocument()
  expect(document.body).not.toHaveTextContent(/Karar|karar ver|Devam et|Durdur|Bitir/)
})

test('a channel nobody is left for is completed and empty', async () => {
  open('sifir-hedef')
  const sms = await card('SMS')
  expect(sms.getByText('Tamamlandı')).toBeVisible()
  expect(sms.getByRole('img')).toHaveAccessibleName('SMS: 0 kişiden 0 kişiye teslim edildi')
  expect(sms.getByRole('img')).toBeEmptyDOMElement()
  expect(sms.queryByRole('button')).not.toBeInTheDocument()
  expect(readSums()[0]).toBe(0)
})

test('409: the screen shows that the channel finished first and nothing is repeated', async () => {
  const { user } = open('iptal-yarisi')
  await user.click(await button('İptal et: SMS'))
  await user.click((await findDialog()).getByRole('button', { name: 'İptal et' }))
  const sms = await card('SMS')
  expect(await sms.findByRole('alert')).toHaveTextContent(/bu arada değişti/)
  expect(sms.getByText('Tamamlandı')).toBeVisible()
  expect(changes()).toEqual(['POST /channels/sms/cancel'])
})

test('the dialog follows the count, and closes when the channel finishes', async () => {
  const state = (retry: number, over: object = {}) =>
    campaign('sending', {
      channels: [
        sms({
          delivery: delivery(3_000, { delivered: 1_088 - retry, retry, failed: 1_912 }, over),
        }),
        email({ delivery: delivery(5_000, { delivered: 1_000 }) }),
      ],
    })
  const { push } = openWith(state(9))
  const { user } = showApp()
  await user.click(await button('İptal et: SMS'))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent(/Kalan 9 kişiye/)
  push(inTime(state(21), 1_000))
  await waitFor(() => expect(dialog).toHaveTextContent(/Kalan 21 kişiye/))
  push(inTime(state(0, { status: 'completed' }), 2_000))
  await dialogGone()
  expect(await (await card('SMS')).findByRole('alert')).toHaveTextContent(/bu arada değişti/)
  expect(changes()).toEqual([])
})

test('a channel with only retries left says when the next one comes', async () => {
  const state = (counts: object, over: object = {}) =>
    campaign('sending', {
      channels: [
        sms({ delivery: delivery(397, counts, over) }),
        email({ delivery: delivery(596, { delivered: 596 }, { status: 'completed' }) }),
      ],
    })
  const { push } = openWith(
    state({ delivered: 396, retry: 1 }, { next_retry_at: fromNow(4 * 60_000 + 30_000) }),
  )
  showApp()
  const text = await card('SMS')
  const left = 'Ana gönderim bitti, hata alanlar tekrar denenecek'
  expect(text.getByText(left)).toBeVisible()
  expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(left)
  expect(text.getByText(/Sıradaki deneme 4 dk (29|3[01]) sn sonra/)).toBeVisible()
  push(inTime(state({ delivered: 396, awaiting: 1 }), 1_000))
  await text.findByText('Sonuç bekleniyor', { selector: 'p' })
  expect(text.queryByText(/Sıradaki deneme/)).toBeNull()
  expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(
    'Ana gönderim bitti, sonuç bekleniyor',
  )
})

test('a lost answer is reported and not repeated', async () => {
  const { user } = open('suruyor')
  server.use(http.post('/api/campaigns/:id/channels/:channel/cancel', () => HttpResponse.error()))
  await user.click(await button('İptal et: SMS'))
  await user.click((await findDialog()).getByRole('button', { name: 'İptal et' }))
  const sms = await card('SMS')
  expect(await sms.findByRole('alert')).toHaveTextContent(/yanıt alınamadı/)
  expect(sms.getByRole('button', { name: 'İptal et: SMS' })).toBeEnabled()
  expect(changes()).toEqual(['POST /channels/sms/cancel'])
})

test('a state read before the cancel does not undo it on screen', async () => {
  const channels = (status: 'sending' | 'cancelling') => [
    sms({ delivery: delivery(3_000, {}, { status }) }),
    email({ delivery: delivery(5_000, {}) }),
  ]
  const { push } = openWith(campaign('sending', { channels: channels('sending') }))
  showApp()
  const text = await card('SMS')
  expect(text.getByText('Gönderiliyor')).toBeVisible()
  push(inTime(campaign('sending', { channels: channels('cancelling') }), 1_000))
  await text.findByText('İptal ediliyor')
  push(inTime(campaign('sending', { channels: channels('sending') }), 500))
  await sleep(300)
  expect(text.getByText('İptal ediliyor')).toBeVisible()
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
          delivery: delivery(5_000, {}, { wait: { reason: 'unavailable', until: at(125_500) } }),
        }),
      ],
    }),
  )
  showApp()
  const smsCard = await screen.findByRole('region', { name: 'SMS' })
  expect(smsCard).toHaveTextContent(/(50|51|49) sn sonra SMS kendiliğinden sürer/)
  expect(screen.getByRole('region', { name: 'Email' })).toHaveTextContent(
    /2 dk [4-6] sn sonra Email kendiliğinden yeniden denenir/,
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

test('every new code has its own Turkish text', () => {
  const unknown = 'Beklenmeyen bir hata oldu.'
  for (const code of ['refused', 'interrupted']) expect(generationError(code)).not.toBe(unknown)
  const generic = requestError(new ApiError(409, 'channel_state_changed'))
  expect(requestError(new ApiError(409, 'not_editable'))).toMatch(/artık değiştirilemez/)
  expect(requestError(new ApiError(409, 'not_editable'))).not.toBe(generic)
  expect(requestError(new ApiError(422, 'not_launchable'))).toMatch(/başlatılamaz/)
  const reasons = ['unrecognized_error', 'unresolved_variable'].map((reason) => ({
    status: 'failed' as const,
    reason,
    count: 1,
  }))
  expect(reasonLines(delivery(2, { failed: 2 }, { reasons }), 'failed')).toEqual([
    { text: 'Gönderim servisi tanınmayan bir hata verdi', count: 1 },
    { text: 'Kişiye özel alan doldurulamadı', count: 1 },
  ])
})
