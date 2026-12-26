import '@/index.css'
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { setupWorker } from 'msw/browser'
import { afterAll, afterEach, beforeAll, expect, test } from 'vitest'
import { page } from 'vitest/browser'
import { render } from 'vitest-browser-react'
import { meta } from '@/mocks/fixtures'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { playScenario } from '@/mocks/server'
import { createAppRouter } from '@/router'

const example = meta.example_prompts[0]!
const worker = setupWorker()
const posts: { path: string; key: string | null }[] = []
let stop = () => {}

beforeAll(async () => {
  await worker.start({ quiet: true })
  worker.events.on('request:start', ({ request }) => {
    if (request.method !== 'POST') return
    posts.push({
      path: new URL(request.url).pathname,
      key: request.headers.get('idempotency-key'),
    })
  })
})
afterEach(async () => {
  stop()
  worker.resetHandlers()
  posts.length = 0
  await page.viewport(1366, 768)
})
afterAll(() => worker.stop())

async function open(path: string, scenario: ScenarioName, startedAt = Date.now()) {
  const server = playScenario(scenarios[scenario], { startedAt })
  stop = server.stop
  worker.use(...server.handlers)
  const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }))
  return { router, screen: await render(<RouterProvider router={router} />) }
}

const caret = () => document.querySelector('main [data-caret]')

test('an example fills the box without sending it', async () => {
  const { screen } = await open('/', 'sorunsuz-yazim')
  await screen.getByRole('button', { name: example.title }).click()
  await expect.element(screen.getByRole('textbox')).toHaveValue(example.text)
  expect(posts).toEqual([])
})

test('test mode keeps text that is not an example and explains why', async () => {
  const { screen } = await open('/', 'sorunsuz-yazim')
  await screen.getByRole('textbox').fill('Herkese merhaba de')
  await screen.getByRole('button', { name: 'Kampanyayı hazırla' }).click()
  await expect.element(screen.getByRole('alert')).toMatchTextContent(/yalnızca örnek istekler/)
  await expect.element(screen.getByRole('textbox')).toHaveValue('Herkese merhaba de')
})

test('a double click creates one campaign', async () => {
  const { screen, router } = await open('/', 'sorunsuz-yazim')
  await screen.getByRole('button', { name: example.title }).click()
  const button = screen.getByRole('button', { name: 'Kampanyayı hazırla' }).element() as HTMLElement
  button.click()
  button.click()
  await expect.element(screen.getByRole('region', { name: 'Kitle' })).toBeVisible()
  expect(posts).toHaveLength(1)
  expect(router.state.location.pathname).toBe(`/campaigns/${posts[0]?.key}`)
})

test('trying again after a lost answer sends the same key', async () => {
  const { screen, router } = await open('/', 'yanit-kayboldu')
  await screen.getByRole('button', { name: example.title }).click()
  const button = screen.getByRole('button', { name: 'Kampanyayı hazırla' })
  await button.click()
  await expect.element(screen.getByRole('alert')).toMatchTextContent(/iki kez yapılmaz/)
  await button.click()
  await expect.element(screen.getByRole('region', { name: 'Kitle' })).toBeVisible()
  expect(posts).toHaveLength(2)
  expect(posts[1]?.key).toBe(posts[0]?.key)
  expect(router.state.location.pathname).toBe(`/campaigns/${posts[0]?.key}`)
})

test('history puts waiting decisions first; 100 long rows and an empty list fit 360 px', async () => {
  await page.viewport(360, 640)
  const { screen } = await open('/', 'uzun-gecmis')
  await expect.element(screen.getByRole('listitem').first()).toMatchTextContent(/^Karar bekliyor/)
  expect(screen.getByRole('listitem').elements()).toHaveLength(100)
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(360)
  await screen.unmount()
  stop()
  const empty = await open('/', 'bos-gecmis')
  await expect.element(empty.screen.getByText(/Henüz kampanyan yok/)).toBeVisible()
})

test.each([
  [1366, 768],
  [1280, 690],
  [768, 1024],
  [360, 640],
])('the last written letter stays on screen at %i x %i', async (width, height) => {
  await page.viewport(width, height)
  const { screen } = await open('/campaigns/demo', 'sorunsuz-yazim')
  const ready = screen.getByText('Metinler hazır.')
  let seen = 0
  const hidden: number[] = []
  while (ready.elements().length === 0) {
    const box = caret()?.getBoundingClientRect()
    const footer = screen.getByRole('status').elements()[0]?.closest('.sticky')
    if (box && footer) {
      seen++
      if (box.top < 0 || box.bottom > footer.getBoundingClientRect().top) hidden.push(box.bottom)
    }
    await new Promise(requestAnimationFrame)
  }
  expect(seen).toBeGreaterThan(20)
  expect(hidden).toEqual([])
}, 20_000)

test('following stops once the reader scrolls', async () => {
  await page.viewport(360, 640)
  await open('/campaigns/demo', 'sorunsuz-yazim')
  await expect.poll(() => scrollY, { timeout: 10_000 }).toBeGreaterThan(50)
  dispatchEvent(new WheelEvent('wheel'))
  scrollTo({ top: 0, behavior: 'instant' })
  const before = document.querySelector('main')?.textContent?.length ?? 0
  await expect
    .poll(() => document.querySelector('main')?.textContent?.length, { timeout: 5_000 })
    .toBeGreaterThan(before + 20)
  expect(scrollY).toBe(0)
}, 20_000)

test('text written before the page opened appears at once', async () => {
  // Started long enough ago for the SMS to be complete and the email under way.
  await open('/campaigns/demo', 'sorunsuz-yazim', Date.now() - 3_800)
  await expect.poll(caret).not.toBeNull()
  const sms = document.querySelector('section[aria-label="SMS"]')
  expect(sms?.textContent).toContain('magaza.example/sepet')
})

test('an interrupted text is removed and announced', async () => {
  const { screen } = await open('/campaigns/demo', 'yarida-kalan')
  const sms = screen.getByRole('region', { name: 'SMS' })
  await expect.element(sms, { timeout: 5_000 }).toMatchTextContent(/Sepetindeki/)
  const status = screen.getByRole('status')
  await expect
    .element(status, { timeout: 8_000 })
    .toMatchTextContent(/Yazım yarıda kaldı, baştan yazılıyor/)
  await expect.element(screen.getByText('Metinler hazır.'), { timeout: 10_000 }).toBeVisible()
  expect(sms.element().textContent?.match(/Sepetindeki/g)).toHaveLength(1)
}, 25_000)

test('texts wait until the unsupported condition is accepted', async () => {
  const { screen } = await open('/campaigns/demo', 'desteklenmeyen-kosul')
  const accept = screen.getByRole('button', { name: 'Bu koşul olmadan devam et' })
  await expect.element(accept, { timeout: 5_000 }).toBeVisible()
  expect(screen.getByText(/Kitle onayını bekliyor/).elements()).toHaveLength(2)
  await accept.click()
  await expect.element(screen.getByText(/SMS yazılıyor/)).toBeVisible()
  await expect.element(screen.getByText('Bu koşul olmadan devam ediyorsun.')).toBeVisible()
  expect(posts.map(({ path }) => path)).toEqual(['/api/campaigns/demo/acknowledge-unsupported'])
})

test('a rejected request shows the reason and opens the box with its text', async () => {
  const { screen } = await open('/campaigns/demo', 'reddedilen')
  await expect.element(screen.getByText('Bu istek bir pazarlama kampanyası değil.')).toBeVisible()
  await screen.getByRole('link', { name: 'İsteği düzenle' }).click()
  await expect.element(screen.getByRole('textbox')).toHaveValue('Bana bir makarna tarifi ver.')
})

test('a failed audience shows the reason and is retried on the same campaign', async () => {
  const { screen, router } = await open('/campaigns/demo', 'kural-hatasi')
  await expect.element(screen.getByText(/AI servisi yanıt vermedi/)).toBeVisible()
  await screen.getByRole('button', { name: 'Tekrar dene' }).click()
  await expect.element(screen.getByText('İstek okunuyor.')).toBeVisible()
  expect(router.state.location.pathname).toBe('/campaigns/demo')
})

test('failed texts offer a single retry', async () => {
  const { screen } = await open('/campaigns/demo', 'icerik-hatasi')
  const retry = screen.getByRole('button', { name: 'Tekrar dene' })
  await expect.element(retry).toBeVisible()
  expect(retry.elements()).toHaveLength(1)
  await retry.click()
  await expect.element(screen.getByText(/SMS yazılıyor/)).toBeVisible()
})

test('a failed recipient list says nothing was sent and offers a new campaign', async () => {
  const { screen } = await open('/campaigns/demo', 'alici-hatasi')
  await expect.element(screen.getByText(/Hiç mesaj gitmedi/)).toBeVisible()
  await expect.element(screen.getByRole('link', { name: 'Bu istekle yeni kampanya' })).toBeVisible()
})

test('screen readers hear milestones, not letters', async () => {
  const { screen } = await open('/campaigns/demo', 'sorunsuz-yazim')
  const heard: string[] = []
  const ready = screen.getByText('Metinler hazır.')
  while (ready.elements().length === 0) {
    const live = [...document.querySelectorAll('main :is([role=status],[role=alert],[aria-live])')]
    const text = live.map((element) => element.textContent).join('|')
    if (text && heard.at(-1) !== text) heard.push(text)
    await new Promise(requestAnimationFrame)
  }
  expect(heard).toEqual(['İstek okunuyor.', 'SMS yazılıyor.', 'Email yazılıyor.'])
}, 20_000)
