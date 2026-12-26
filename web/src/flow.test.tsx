import '@/index.css'
import { createBrowserHistory, createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { setupWorker } from 'msw/browser'
import { afterAll, afterEach, beforeAll, expect, onTestFinished, test } from 'vitest'
import { cdp, page, userEvent } from 'vitest/browser'
import { render } from 'vitest-browser-react'
import { type ScenarioName, scenarios } from '@/mocks/scenarios'
import { playScenario } from '@/mocks/server'
import { createAppRouter } from '@/router'

const worker = setupWorker()
let stop = () => {}
beforeAll(() => worker.start({ quiet: true }))
afterEach(async () => {
  stop()
  worker.resetHandlers()
  document.documentElement.style.fontSize = ''
  await reduceMotion(false)
  await page.viewport(1366, 768)
})
afterAll(() => worker.stop())

async function open(
  path: string,
  scenario: ScenarioName,
  history = createMemoryHistory({ initialEntries: [path] }),
) {
  const server = playScenario(scenarios[scenario])
  stop = server.stop
  worker.use(...server.handlers)
  const router = createAppRouter(history)
  return { router, screen: await render(<RouterProvider router={router} />) }
}

const reduceMotion = (on: boolean) =>
  cdp().send('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-reduced-motion', value: on ? 'reduce' : '' }],
  })

/** Presses Tab until the control with this name has the focus, and checks that the focus shows. */
async function tabTo(name: string) {
  for (let i = 0; i < 40; i++) {
    const el = document.activeElement
    if (el?.matches('button, a, textarea') && (el.textContent === name || el.id === name)) {
      expect(getComputedStyle(el).outlineStyle, `${name} shows no focus`).not.toBe('none')
      return
    }
    await userEvent.keyboard('{Tab}')
  }
  throw new Error(`Tab never reached "${name}"`)
}
async function press(name: string) {
  await tabTo(name)
  await userEvent.keyboard('{Enter}')
}

test('from request to launch and stop with the keyboard alone', async () => {
  const { screen } = await open('/', 'sorunsuz-yazim')
  await expect.element(screen.getByRole('textbox')).toBeVisible()
  await press('Terk edilen sepet')
  await expect.element(screen.getByRole('textbox')).toHaveFocus()
  await press('Kampanyayı hazırla')

  const next = screen.getByRole('button', { name: 'Kitleyi kontrol et' })
  await expect.element(next, { timeout: 20_000 }).toBeEnabled()
  await press('Kitleyi kontrol et')
  await expect.element(screen.getByRole('group', { name: '1. adım' })).toHaveFocus()
  await press('Mesajlara geç')

  await press('Elle düzelt')
  const text = screen.getByRole('textbox', { name: 'SMS metni' })
  await expect.element(text).toHaveFocus()
  await userEvent.keyboard('{Control>}a{/Control}Bu hafta %15 indirim: magaza.example/sepet')
  await press('Kaydet')
  await expect.element(text).not.toBeInTheDocument()
  await press('Kontrole geç')
  await press('Gönderimi başlat')
  const dialog = screen.getByRole('alertdialog')
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await press('Gönder')

  await expect.element(screen.getByRole('heading', { level: 1 })).toHaveFocus()
  await expect.element(screen.getByRole('button', { name: "SMS'i durdur" }), { timeout: 5_000 }).toBeVisible()
  await press("SMS'i durdur")
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await press('Durdur')
  await expect.element(screen.getByText("SMS'i durdurdun.")).toBeVisible()
  await expect.element(dialog).not.toBeInTheDocument()
  await press('Bitir')
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await press('Bitir')
  await expect.element(screen.getByText('Sen bitirdin'), { timeout: 5_000 }).toBeVisible()
}, 60_000)

test('reduced motion: nothing moves and nothing is missing', async () => {
  await reduceMotion(true)
  expect(matchMedia('(prefers-reduced-motion: reduce)').matches).toBe(true)
  const moving = () =>
    document
      .getAnimations()
      .filter((a) => a.playState === 'running' && Number(a.effect?.getComputedTiming().duration) > 1)

  const writing = await open('/campaigns/demo', 'sorunsuz-yazim')
  await expect.element(writing.screen.getByText('SMS yazılıyor.'), { timeout: 8_000 }).toBeVisible()
  expect(moving()).toEqual([])
  await expect
    .element(writing.screen.getByText(/magaza.example\/sepet RET yaz 1234/), { timeout: 15_000 })
    .toBeVisible()
  await writing.screen.unmount()
  stop()

  const { screen } = await open('/campaigns/demo', 'suruyor')
  const sms = screen.getByRole('region', { name: 'SMS' })
  await expect.element(sms.getByText('Teslim edildi')).toBeVisible()
  await expect.element(sms.getByText('Tekrar denenecek')).toBeVisible()
  await new Promise((resolve) => setTimeout(resolve, 1_500))
  expect(moving()).toEqual([])
  await sms.getByRole('button', { name: "SMS'i durdur" }).click()
  await expect.element(screen.getByRole('alertdialog')).toBeVisible()
  expect(moving()).toEqual([])
}, 40_000)

function expectNoOverflow(width: number) {
  expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(width)
  // Hover and touch areas reach up to 0.75 rem into the padding on purpose.
  const margin = 0.75 * Number.parseFloat(getComputedStyle(document.documentElement).fontSize) + 1
  for (const el of document.querySelectorAll('main *')) {
    const { display, overflowX } = getComputedStyle(el)
    if (display === 'inline' || el.closest('svg') || el.closest('.sr-only')) continue
    if (el.scrollWidth > el.clientWidth + margin && el.clientWidth > 0)
      throw new Error(`${width}px: ${el.tagName} ${overflowX} "${el.textContent?.slice(0, 60)}" overflows`)
  }
}

/** The last one is a 1280 px window with the text size doubled. */
const windows = [[1366, 16], [768, 16], [360, 16], [320, 16], [1280, 32]] as const

test.each(windows)('the worst realistic data fits every step at %i px, %i px text', async (width, size) => {
  await page.viewport(width, 740)
  document.documentElement.style.fontSize = `${size}px`
  const home = await open('/', 'en-kotu-veri')
  await expect.element(home.screen.getByRole('link', { name: 'SMS at' }).first()).toBeVisible()
  expectNoOverflow(width)
  await home.screen.unmount()
  stop()

  const { screen } = await open('/campaigns/demo', 'en-kotu-veri')
  await expect.element(screen.getByRole('button', { name: 'Mesajlara geç' })).toBeVisible()
  expectNoOverflow(width)
  await screen.getByRole('button', { name: 'Mesajlara geç' }).click()
  await expect.element(screen.getByRole('region', { name: 'Email' })).toBeVisible()
  await expect.element(screen.getByText(/^Düğme şu adresi açar: https:/)).toBeInTheDocument()
  expectNoOverflow(width)
})

test.each(windows)('the worst realistic data fits the review and the tracking at %i px, %i px text', async (width, size) => {
  await page.viewport(width, 740)
  document.documentElement.style.fontSize = `${size}px`
  const { screen } = await open('/campaigns/demo', 'en-kotu-veri')
  await screen.getByRole('button', { name: 'Mesajlara geç' }).click()
  await screen.getByRole('button', { name: 'Kontrole geç' }).click()
  await expect.element(screen.getByRole('region', { name: 'Kontrol' })).toBeVisible()
  expectNoOverflow(width)
  await screen.unmount()
  stop()
  const tracking = await open('/campaigns/demo', 'butun-nedenler')
  await expect.element(tracking.screen.getByRole('heading', { level: 1 })).toBeVisible()
  expectNoOverflow(width)
})

test('leaving with an unsaved text asks first', async () => {
  // Only the browser's own history hears that the tab is about to close.
  const before = location.href
  window.history.pushState(null, '', '/campaigns/demo')
  onTestFinished(() => window.history.replaceState(null, '', before))
  const { screen, router } = await open('/campaigns/demo', 'uyarilar', createBrowserHistory())
  await screen.getByRole('button', { name: 'Mesajlara geç' }).click()
  await screen.getByRole('button', { name: 'Elle düzelt' }).first().click()
  const unload = () => {
    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)
    return event.defaultPrevented
  }
  expect(unload()).toBe(false)
  const text = screen.getByRole('textbox', { name: 'SMS metni' })
  await text.fill('Yeni metin')
  expect(unload()).toBe(true)

  await screen.getByRole('link', { name: 'Kampanyalar' }).click()
  const dialog = screen.getByRole('alertdialog')
  await expect.element(dialog.getByRole('button', { name: 'Sayfada kal' })).toHaveFocus()
  await userEvent.keyboard('{Enter}')
  await expect.element(dialog).not.toBeInTheDocument()
  await expect.element(text).toHaveValue('Yeni metin')
  expect(router.state.location.pathname).toBe('/campaigns/demo')

  await screen.getByRole('link', { name: 'Kampanyalar' }).click()
  await dialog.getByRole('button', { name: 'Sil ve çık' }).click()
  await expect.element(screen.getByRole('textbox', { name: /Kime, ne göndermek/ })).toBeVisible()
})
