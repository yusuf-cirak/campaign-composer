import '@/index.css'
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { http, HttpResponse } from 'msw'
import { setupWorker } from 'msw/browser'
import { afterAll, afterEach, beforeAll, expect, test } from 'vitest'
import { page, userEvent } from 'vitest/browser'
import { render } from 'vitest-browser-react'
import { smsSize } from '@/lib/preparation'
import { meta } from '@/mocks/fixtures'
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
    changes.push(`${request.method} ${new URL(request.url).pathname.replace('/api/campaigns/demo', '')}`)
  })
})
afterEach(async () => {
  stop()
  worker.resetHandlers()
  changes.length = 0
  await page.viewport(1366, 768)
})
afterAll(() => worker.stop())

async function open(scenario: ScenarioName, step: 1 | 2 | 3 = 1) {
  const server = playScenario(scenarios[scenario])
  stop = server.stop
  worker.use(...server.handlers)
  const router = createAppRouter(createMemoryHistory({ initialEntries: ['/campaigns/demo'] }))
  const screen = await render(<RouterProvider router={router} />)
  if (step >= 2) await screen.getByRole('button', { name: 'Mesajlara geç' }).click()
  if (step === 3) await screen.getByRole('button', { name: 'Kontrole geç' }).click()
  const card = (name: 'SMS' | 'Email' | 'Kitle') => screen.getByRole('region', { name })
  const button = (name: string) => screen.getByRole('button', { name, exact: true })
  return { screen, card, button }
}

const steps = [1, 2, 3] as const
const sizes = [
  [1366, 768],
  [1280, 690],
  [1280, 642],
  [768, 1024],
  [360, 640],
] as const
const longest: ScenarioName[] = ['uyarilar', 'kapali-adresler']

test.each(
  longest.flatMap((name) =>
    steps.flatMap((step) => sizes.map(([width, height]) => [name, step, width, height] as const)),
  ),
)('%s, step %i fits %i x %i', async (name, step, width, height) => {
  await page.viewport(width, height)
  const { button } = await open(name, step)
  const root = document.documentElement
  await expect
    .element(button(['Mesajlara geç', 'Kontrole geç', 'Gönderimi başlat'][step - 1]!))
    .toBeInViewport()
  expect(root.scrollWidth).toBeLessThanOrEqual(width)
  if (width >= 1280) expect(root.scrollHeight).toBeLessThanOrEqual(height)
})

test('an open instruction box and the email editor still fit 1280 x 690', async () => {
  await page.viewport(1280, 690)
  const { card } = await open('uyarilar', 2)
  await card('SMS').getByRole('button', { name: 'Düzenleme iste' }).click()
  await card('Email').getByRole('button', { name: 'Elle düzelt' }).click()
  await expect.element(card('Email').getByLabelText('Konu')).toHaveFocus()
  expect(document.documentElement.scrollHeight).toBeLessThanOrEqual(690)
  const save = card('Email').getByRole('button', { name: 'Kaydet' })
  save.element().scrollIntoView()
  await expect.element(save).toBeInViewport()
})

test('writing leads to the steps', async () => {
  const { screen, button } = await open('sorunsuz-yazim')
  await expect.element(button('Kitleyi kontrol et')).toBeDisabled()
  await expect.element(screen.getByText('Metinler hazır.'), { timeout: 15_000 }).toBeVisible()
  await button('Kitleyi kontrol et').click()
  await expect.element(screen.getByRole('heading', { name: 'Bundan çıkan kitle' })).toBeVisible()
  expect(document.activeElement?.getAttribute('aria-label')).toBe('1. adım')
}, 20_000)

test('the reason for not going on is next to the button', async () => {
  const { screen, button } = await open('uzun-sms', 2)
  await expect.element(button('Kontrole geç')).toBeDisabled()
  await expect.element(screen.getByRole('status')).toMatchTextContent(/^SMS \d+ karakter\. \d+ karakter kısalt\.$/)
})

test('an instruction survives closing the box, moving between steps and a 422', async () => {
  const { screen, card, button } = await open('kapali-adresler', 2)
  const toggle = card('SMS').getByRole('button', { name: 'Düzenleme iste' })
  const box = card('SMS').getByRole('textbox')
  await toggle.click()
  await expect.element(box).toHaveFocus()
  await box.fill('Emoji ekle')
  await toggle.click()
  await expect.element(box).not.toBeInTheDocument()
  await button('Geri').click()
  await button('Mesajlara geç').click()
  await toggle.click()
  await expect.element(box).toHaveValue('Emoji ekle')
  await card('SMS').getByRole('button', { name: 'Gönder' }).click()
  await expect.element(screen.getByRole('alert')).toMatchTextContent(/yalnızca örnekler/)
  await expect.element(box).toHaveValue('Emoji ekle')
})

test('an instruction rewrites only its own message; others can be typed in but not saved', async () => {
  const { card } = await open('kapali-adresler', 2)
  await card('Email').getByRole('button', { name: 'Elle düzelt' }).click()
  await card('SMS').getByRole('button', { name: 'Düzenleme iste' }).click()
  await card('SMS').getByRole('button', { name: meta.example_instructions.sms[0]! }).click()
  await card('SMS').getByRole('button', { name: 'Gönder' }).click()
  const subject = card('Email').getByLabelText('Konu')
  await expect.element(card('Email').getByRole('button', { name: 'Kaydet' })).toBeDisabled()
  await expect.element(card('Email').getByText('SMS yazılıyor, bitince kaydedebilirsin.')).toBeVisible()
  await expect.element(card('SMS').getByRole('switch')).toHaveAttribute('aria-disabled', 'true')
  await subject.fill('Yeni konu')
  await expect.element(card('SMS').getByText(/Sepetin seni bekliyor/), { timeout: 5_000 }).toBeVisible()
  await expect.element(card('Email').getByRole('button', { name: 'Kaydet' }), { timeout: 5_000 }).toBeEnabled()
  await expect.element(subject).toHaveValue('Yeni konu')
  expect(changes).toEqual(['POST /content/sms/revise'])
})

test('a live update keeps unsaved text and shows both versions', async () => {
  const { card } = await open('baska-sekme', 2)
  await card('SMS').getByRole('button', { name: 'Elle düzelt' }).click()
  const box = card('SMS').getByLabelText('SMS metni')
  await box.fill('Benim metnim')
  await expect.element(card('SMS').getByText(/Bu metin sen yazarken değişti/), { timeout: 12_000 }).toBeVisible()
  await expect.element(card('SMS').getByText(/magaza\.example RET/)).toBeVisible()
  await expect.element(box).toHaveValue('Benim metnim')
  await card('SMS').getByRole('button', { name: 'Yenisini al' }).click()
  await expect.element(box).not.toBeInTheDocument()
  expect(changes).toEqual([])
}, 20_000)

test('stale version: another field changed, so the save is repeated once', async () => {
  const { card } = await open('eski-version', 2)
  await card('SMS').getByRole('button', { name: 'Elle düzelt' }).click()
  await card('SMS').getByLabelText('SMS metni').fill('Benim metnim')
  await card('SMS').getByRole('button', { name: 'Kaydet' }).click()
  await expect.element(card('SMS').getByText('Benim metnim RET yaz 1234')).toBeVisible()
  await expect.element(card('Email').getByText('Diğer sekmede yazılan konu')).toBeVisible()
  expect(changes).toEqual(['PATCH /content/sms', 'PATCH /content/sms'])
})

test('stale version: the same text changed, so the marketer chooses', async () => {
  const { card } = await open('ayni-metin', 2)
  await card('SMS').getByRole('button', { name: 'Elle düzelt' }).click()
  await card('SMS').getByLabelText('SMS metni').fill('Benim metnim')
  await card('SMS').getByRole('button', { name: 'Kaydet' }).click()
  await expect.element(card('SMS').getByText(/Diğer sekmede yazılan SMS/)).toBeVisible()
  await expect.element(card('SMS').getByLabelText('SMS metni')).toHaveValue('Benim metnim')
  expect(changes).toHaveLength(1)
  await card('SMS').getByRole('button', { name: 'Benimkini kaydet' }).click()
  await expect.element(card('SMS').getByText('Benim metnim RET yaz 1234')).toBeVisible()
  expect(changes).toHaveLength(2)
})

test('a lost answer while saving keeps the text', async () => {
  const { screen, card } = await open('kapali-adresler', 2)
  worker.use(http.patch('/api/campaigns/:id/content/:channel', () => HttpResponse.error()))
  await card('SMS').getByRole('button', { name: 'Elle düzelt' }).click()
  await card('SMS').getByLabelText('SMS metni').fill('Benim metnim')
  await card('SMS').getByRole('button', { name: 'Kaydet' }).click()
  await expect.element(screen.getByRole('alert')).toMatchTextContent(/yanıt alınamadı/)
  await expect.element(card('SMS').getByLabelText('SMS metni')).toHaveValue('Benim metnim')
})

test('switches do not call the AI; a missing text is written on request', async () => {
  const { card } = await open('eksik-metin')
  const sms = card('SMS')
  await expect.element(sms.getByRole('button', { name: 'Metni üret' })).toBeVisible()
  expect(changes).toEqual([])
  await sms.getByRole('button', { name: 'Metni üret' }).click()
  await expect.element(sms.getByText(/RET yaz 1234/), { timeout: 8_000 }).toBeVisible()
  expect(changes).toEqual(['POST /content/generate'])
}, 12_000)

test('turning a channel off keeps its text; blocked addresses change the count', async () => {
  const { screen, card, button } = await open('kapali-adresler')
  await expect.element(screen.getByText(/Sabit hat, SMS alamaz/)).toBeVisible()
  await screen.getByRole('switch', { name: 'Kapalı adresleri de dene' }).click()
  await expect.element(card('Kitle').getByText('3.184')).toBeVisible()
  await button('Mesajlara geç').click()
  const sms = card('SMS').getByRole('switch', { name: 'SMS kanalı' })
  await sms.click()
  await expect.element(card('SMS').getByText(/Metin saklanıyor/)).toBeVisible()
  await sms.click()
  await expect.element(card('SMS').getByText(/magaza\.example\/sepet RET/)).toBeVisible()
  expect(changes).toEqual(['PATCH /audience', 'PATCH /channels', 'PATCH /channels'])
})

test('nobody for SMS: the channel must be turned off first', async () => {
  const { screen, card, button } = await open('sifir-kisi', 2)
  await expect.element(screen.getByRole('status')).toMatchTextContent(/SMS alacak kimse yok/)
  await card('SMS').getByRole('button', { name: "SMS'i kapat" }).click()
  await expect.element(button('Kontrole geç')).toBeEnabled()
})

test('a failed instruction keeps the old text and can be retried', async () => {
  const { card } = await open('talimat-basarisiz', 2)
  await expect.element(card('SMS').getByText(/yarıda kesildi\. Önceki metin duruyor/)).toBeVisible()
  await expect.element(card('SMS').getByText(/Sepetindeki ürünler/)).toBeVisible()
  await card('SMS').getByRole('button', { name: 'Tekrar dene' }).click()
  await expect.element(card('SMS').getByText(/SMS değiştirilemedi/)).not.toBeInTheDocument()
})

test('SMS length includes the opt-out text and letters outside the GSM alphabet', () => {
  expect(smsSize('a'.repeat(147), ' RET yaz 1234')).toEqual({ characters: 160, limit: 160, parts: 1 })
  expect(smsSize('ş'.repeat(147), ' RET yaz 1234').parts).toBe(3)
  expect(smsSize('€'.repeat(80), ' RET yaz 1234').parts).toBe(2)
})

test('HTML in a message stays text; the variable shows a sample name', async () => {
  const { card } = await open('uyarilar', 2)
  await expect.element(card('Email').getByText(/<img src=x/)).toMatchTextContent(/<b>Merhaba<\/b> Elif/)
  expect(document.querySelector('main img')).toBeNull()
})

test('review shows every warning', async () => {
  const { screen } = await open('uyarilar', 3)
  for (const text of [
    /bütün müşterilere gidiyor/,
    /Uygulanamayan koşul: Kedisi olan müşteriler/,
    /7 kapalı telefon ve 12 kapalı email adresi de denenecek/,
    /SMS metnindeki indirim/,
  ])
    await expect.element(screen.getByText(text)).toBeInViewport({ ratio: 1 })
})

test('double clicking to the review never launches; the dialog starts on cancel', async () => {
  const { screen, button } = await open('kapali-adresler', 2)
  await button('Kontrole geç').dblClick()
  const dialog = screen.getByRole('alertdialog')
  await expect.element(dialog).toMatchTextContent(/3\.000 SMS ve 5\.000 email gönderilsin mi/)
  await expect.element(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus()
  await userEvent.keyboard('{Enter}')
  await expect.element(dialog).not.toBeInTheDocument()
  expect(changes).toEqual([])
})

test('a double click on send launches once', async () => {
  const { screen, button } = await open('kapali-adresler', 3)
  await button('Gönderimi başlat').click()
  const send = button('Gönder').element() as HTMLElement
  send.click()
  send.click()
  await expect.element(screen.getByRole('heading', { name: 'Alıcılar hazırlanıyor' })).toBeVisible()
  expect(changes).toEqual(['POST /launch'])
})

test('launching an outdated campaign asks again', async () => {
  const { screen, button } = await open('eski-version', 3)
  await button('Gönderimi başlat').click()
  await button('Gönder').click()
  await expect.element(screen.getByRole('alert')).toMatchTextContent(/bu arada değişti/)
  await expect.element(screen.getByRole('alertdialog')).not.toBeInTheDocument()
  await expect.element(screen.getByText('Diğer sekmede yazılan konu')).toBeVisible()
  expect(changes).toEqual(['POST /launch'])
  await button('Gönderimi başlat').click()
  await button('Gönder').click()
  await expect.element(screen.getByRole('heading', { name: 'Alıcılar hazırlanıyor' })).toBeVisible()
})

test('a change while the dialog is open closes it', async () => {
  const { screen, button } = await open('baska-sekme', 3)
  await button('Gönderimi başlat').click()
  await expect.element(screen.getByRole('alertdialog')).toBeVisible()
  await expect.element(screen.getByRole('alert'), { timeout: 12_000 }).toMatchTextContent(/yeniden kontrol et/)
  await expect.element(screen.getByRole('alertdialog')).not.toBeInTheDocument()
  expect(changes).toEqual([])
}, 20_000)

test('a lost launch answer shows what really happened, without a second launch', async () => {
  const { screen, button } = await open('baslatma-yaniti-kayboldu', 3)
  await button('Gönderimi başlat').click()
  await button('Gönder').click()
  await expect.element(screen.getByRole('heading', { name: 'Alıcılar hazırlanıyor' })).toBeVisible()
  expect(changes).toEqual(['POST /launch'])
})

test('a launch that never arrived is reported and not repeated', async () => {
  const { screen, button } = await open('kapali-adresler', 3)
  worker.use(http.post('/api/campaigns/:id/launch', () => HttpResponse.error()))
  await button('Gönderimi başlat').click()
  await button('Gönder').click()
  await expect.element(screen.getByRole('alert')).toMatchTextContent(/başlamamış görünüyor/)
  expect(changes).toEqual(['POST /launch'])
})
