import '@/index.css'
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { http, HttpResponse } from 'msw'
import { setupWorker } from 'msw/browser'
import { afterAll, afterEach, beforeAll, expect, test, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { playScenario } from '@/mocks/server'
import { createAppRouter } from '@/router'

const worker = setupWorker()
let stop = () => {}
beforeAll(() => worker.start({ quiet: true }))
afterEach(() => {
  stop()
  worker.resetHandlers()
  vi.restoreAllMocks()
})
afterAll(() => worker.stop())

function open(path: string, scenario: ScenarioName = 'suruyor') {
  const server = playScenario(scenarios[scenario])
  stop = server.stop
  worker.use(...server.handlers)
  const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }))
  return render(<RouterProvider router={router} />)
}

test('home lists campaigns and shows the mode', async () => {
  const screen = await open('/')
  await expect.element(screen.getByText('Test modu')).toBeVisible()
  await expect.element(screen.getByText('Karar bekliyor')).toBeVisible()
})

test('campaign page follows the stream', async () => {
  const screen = await open('/campaigns/demo', 'yarida-kalan')
  await expect.element(screen.getByText(/Yazım yarıda kaldı, baştan yazılıyor/), { timeout: 8_000 }).toBeVisible()
}, 10_000)

test('unknown address and unknown campaign have their own messages', async () => {
  const page = await open('/yok')
  await expect.element(page.getByText('Sayfa bulunamadı')).toBeVisible()
  await page.unmount()
  stop()
  const missing = await open('/campaigns/baska')
  await expect.element(missing.getByText('Kampanya bulunamadı')).toBeVisible()
})

test('a response outside the contract shows an error instead of wrong data', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  const screen = await open('/campaigns/demo')
  await screen.unmount()
  worker.use(http.get('/api/campaigns/:id', () => HttpResponse.json({ id: 'demo' })))
  const router = createAppRouter(createMemoryHistory({ initialEntries: ['/campaigns/demo'] }))
  const broken = await render(<RouterProvider router={router} />)
  await expect.element(broken.getByText('Sayfa açılamadı')).toBeVisible()
})

test('a server that is down shows loading, then an error inside the page layout', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  worker.use(http.get('/api/campaigns/:id', () => new HttpResponse(null, { status: 502 })))
  const router = createAppRouter(createMemoryHistory({ initialEntries: ['/campaigns/demo'] }))
  const screen = await render(<RouterProvider router={router} />)
  await expect.element(screen.getByText('Yükleniyor…')).toBeVisible()
  const main = screen.getByRole('main')
  await expect.element(main.getByText('Sayfa açılamadı'), { timeout: 8_000 }).toBeVisible()
}, 10_000)

test('Geologica from the bundle covers Turkish letters and the lira sign', async () => {
  const text = 'ğşıİ₺'
  await document.fonts.load('16px "Geologica Variable"', text)
  for (const letter of text) {
    const faces = await document.fonts.load('16px "Geologica Variable"', letter)
    expect(faces, letter).toHaveLength(1)
    expect(faces[0]?.status).toBe('loaded')
  }
  expect(getComputedStyle(document.documentElement).fontFamily).toContain('Geologica Variable')
})
