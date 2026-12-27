import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import { audienceBlockers, launchBlockers, smsSize } from '@/lib/preparation'
import { audience, campaign, email, meta, sms } from '@/mocks/fixtures'
import type { ScenarioName } from '@/mocks/scenarios'
import { button, card, changes, play, showApp } from '@/test/app'
import { server } from '@/test/server'

async function open(scenario: ScenarioName, step: 1 | 2 | 3 = 1) {
  play(scenario)
  const { user } = showApp()
  if (step >= 2) await user.click(await button('Mesajlara geç'))
  if (step === 3) await user.click(await button('Kontrole geç'))
  const click = async (name: string) => user.click(await button(name))
  const clickIn = async (where: 'SMS' | 'Email', name: string) =>
    user.click((await card(where)).getByRole('button', { name }))
  const fill = async (box: HTMLElement, text: string) => {
    await user.clear(box)
    await user.type(box, text)
  }
  return { user, click, clickIn, fill }
}

/** The preview marks the opt-out text on its own, so the whole message is read from the card. */
const shows = (name: 'SMS' | 'Email', text: string | RegExp) =>
  waitFor(() => expect(screen.getByRole('region', { name })).toHaveTextContent(text))

const dialogGone = () =>
  waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

test('writing leads to the steps', async () => {
  const { click } = await open('sorunsuz-yazim')
  expect(await button('Kitleyi kontrol et')).toBeDisabled()
  await screen.findByText('Metinler hazır.', {}, { timeout: 15_000 })
  await click('Kitleyi kontrol et')
  expect(await screen.findByRole('heading', { name: 'Bundan çıkan kitle' })).toBeVisible()
  expect(screen.getByRole('group', { name: '1. adım' })).toHaveFocus()
})

test('the reason for not going on is next to the button', async () => {
  await open('uzun-sms', 2)
  expect(await button('Kontrole geç')).toBeDisabled()
  expect(screen.getByRole('status')).toHaveTextContent(
    /^SMS \d+ karakter\. \d+ karakter kısalt\.$/,
  )
})

test('an instruction survives closing the box, moving between steps and a 422', async () => {
  const { click, clickIn, fill } = await open('kapali-adresler', 2)
  const box = async () => (await card('SMS')).getByRole('textbox')
  await clickIn('SMS', 'Düzenleme iste')
  expect(await box()).toHaveFocus()
  await fill(await box(), 'Emoji ekle')
  await clickIn('SMS', 'Düzenleme iste')
  expect((await card('SMS')).queryByRole('textbox')).not.toBeInTheDocument()
  await click('Geri')
  await click('Mesajlara geç')
  await clickIn('SMS', 'Düzenleme iste')
  expect(await box()).toHaveValue('Emoji ekle')
  await clickIn('SMS', 'Gönder')
  expect(await screen.findByRole('alert')).toHaveTextContent(/yalnızca örnekler/)
  expect(await box()).toHaveValue('Emoji ekle')
})

test('an open edit closes the launch and the instruction of its card', async () => {
  const { clickIn } = await open('kapali-adresler', 2)
  const sms = await card('SMS')
  expect(await button('Kontrole geç')).toBeEnabled()
  expect(sms.getByRole('button', { name: 'Düzenleme iste' })).toBeVisible()
  await clickIn('SMS', 'Elle düzelt')
  expect(await button('Kontrole geç')).toBeDisabled()
  expect(screen.getByText('SMS değişikliğini kaydet veya vazgeç.')).toBeVisible()
  expect(sms.queryByRole('button', { name: 'Düzenleme iste' })).not.toBeInTheDocument()
  await clickIn('SMS', 'Vazgeç')
  expect(await button('Kontrole geç')).toBeEnabled()
})

test('an instruction longer than 500 letters cannot be sent', async () => {
  const { user, clickIn } = await open('kapali-adresler', 2)
  await clickIn('SMS', 'Düzenleme iste')
  const sms = await card('SMS')
  await user.paste('ş'.repeat(500))
  expect(sms.getByText('500/500 karakter')).toBeVisible()
  expect(sms.getByRole('button', { name: 'Gönder' })).toBeEnabled()
  await user.paste('ş')
  expect(sms.getByText('501/500 karakter. 1 karakter kısalt.')).toBeVisible()
  expect(sms.getByRole('textbox')).toBeInvalid()
  expect(sms.getByRole('button', { name: 'Gönder' })).toBeDisabled()
  expect(changes()).toEqual([])
})

test('an instruction rewrites only its own message; others can be typed in but not saved', async () => {
  const { clickIn, fill } = await open('kapali-adresler', 2)
  await clickIn('Email', 'Elle düzelt')
  const email = await card('Email')
  const sms = await card('SMS')
  const subject = email.getByLabelText('Konu')
  expect(subject).toHaveFocus()
  await clickIn('SMS', 'Düzenleme iste')
  await clickIn('SMS', meta.example_instructions.sms[0]!)
  await clickIn('SMS', 'Gönder')
  await email.findByText('SMS yazılıyor, bitince kaydedebilirsin.')
  expect(email.getByRole('button', { name: 'Kaydet' })).toBeDisabled()
  expect(sms.getByRole('switch')).toHaveAttribute('aria-disabled', 'true')
  await fill(subject, 'Yeni konu')
  await sms.findByText(/Sepetin seni bekliyor/)
  await waitFor(() => expect(email.getByRole('button', { name: 'Kaydet' })).toBeEnabled())
  expect(subject).toHaveValue('Yeni konu')
  expect(changes()).toEqual(['POST /content/sms/revise'])
})

test('a live update keeps unsaved text and shows both versions', async () => {
  const { clickIn, fill } = await open('baska-sekme', 2)
  await clickIn('SMS', 'Elle düzelt')
  const sms = await card('SMS')
  const box = sms.getByLabelText('SMS metni')
  await fill(box, 'Benim metnim')
  await sms.findByText(/Bu metin sen yazarken değişti/, {}, { timeout: 12_000 })
  await shows('SMS', /magaza\.example RET/)
  expect(box).toHaveValue('Benim metnim')
  await clickIn('SMS', 'Yenisini al')
  expect(box).not.toBeInTheDocument()
  expect(changes()).toEqual([])
})

test('stale version: another field changed, so the save is repeated once', async () => {
  const { clickIn, fill } = await open('eski-version', 2)
  await clickIn('SMS', 'Elle düzelt')
  await fill((await card('SMS')).getByLabelText('SMS metni'), 'Benim metnim')
  await clickIn('SMS', 'Kaydet')
  await shows('SMS', 'Benim metnim RET yaz 1234')
  await (await card('Email')).findByText('Diğer sekmede yazılan konu')
  expect(changes()).toEqual(['PATCH /content/sms', 'PATCH /content/sms'])
})

test('stale version: the same text changed, so the marketer chooses', async () => {
  const { clickIn, fill } = await open('ayni-metin', 2)
  await clickIn('SMS', 'Elle düzelt')
  const sms = await card('SMS')
  await fill(sms.getByLabelText('SMS metni'), 'Benim metnim')
  await clickIn('SMS', 'Kaydet')
  await sms.findByText(/Diğer sekmede yazılan SMS/)
  expect(sms.getByLabelText('SMS metni')).toHaveValue('Benim metnim')
  expect(changes()).toHaveLength(1)
  await clickIn('SMS', 'Benimkini kaydet')
  await shows('SMS', 'Benim metnim RET yaz 1234')
  expect(changes()).toHaveLength(2)
})

test('a lost answer while saving keeps the text', async () => {
  const { clickIn, fill } = await open('kapali-adresler', 2)
  server.use(http.patch('/api/campaigns/:id/content/:channel', () => HttpResponse.error()))
  await clickIn('SMS', 'Elle düzelt')
  const box = (await card('SMS')).getByLabelText('SMS metni')
  await fill(box, 'Benim metnim')
  await clickIn('SMS', 'Kaydet')
  expect(await screen.findByRole('alert')).toHaveTextContent(/yanıt alınamadı/)
  expect(box).toHaveValue('Benim metnim')
})

test('switches do not call the AI; a missing text is written on request', async () => {
  const { clickIn } = await open('eksik-metin')
  await button('Metni üret')
  expect(changes()).toEqual([])
  await clickIn('SMS', 'Metni üret')
  await (await card('SMS')).findByText(/RET yaz 1234/, {}, { timeout: 8_000 })
  expect(changes()).toEqual(['POST /content/generate'])
})

test('turning a channel off keeps its text; blocked addresses change the count', async () => {
  const { user, click } = await open('kapali-adresler')
  expect(await screen.findByText(/Sabit hat, SMS alamaz/)).toBeVisible()
  await user.click(screen.getByRole('switch', { name: 'Kapalı adresleri de dene' }))
  await (await card('Kitle')).findByText('3.184')
  await click('Mesajlara geç')
  const sms = await card('SMS')
  await user.click(sms.getByRole('switch', { name: 'SMS kanalı' }))
  await sms.findByText(/Metin saklanıyor/)
  await user.click(sms.getByRole('switch', { name: 'SMS kanalı' }))
  await shows('SMS', /magaza\.example\/sepet RET/)
  expect(changes()).toEqual(['PATCH /audience', 'PATCH /channels', 'PATCH /channels'])
})

test('nobody for SMS: the channel must be turned off first', async () => {
  const { clickIn } = await open('sifir-kisi', 2)
  expect(screen.getByRole('status')).toHaveTextContent(/SMS alacak kimse yok/)
  await clickIn('SMS', "SMS'i kapat")
  await waitFor(() => expect(screen.getByRole('button', { name: 'Kontrole geç' })).toBeEnabled())
})

test('nobody in the whole audience: the screen says so and the launch stays closed', () => {
  const empty = campaign('ready', {
    audience: { ...audience, unique_recipients: 0 },
    channels: [sms({ recipients: 0, content: null }), email({ recipients: 0, content: null })],
  })
  expect(audienceBlockers(empty)).toEqual(['Bu kitlede kimse yok. Kitleyi değiştir.'])
  expect(launchBlockers(empty, [])).toContain('Bu kitlede kimse yok. Kitleyi değiştir.')
})

test('a failed instruction keeps the old text and can be retried', async () => {
  const { clickIn } = await open('talimat-basarisiz', 2)
  const sms = await card('SMS')
  expect(sms.getByText(/yarıda kesildi\. Önceki metin duruyor/)).toBeVisible()
  expect(sms.getByText(/Sepetindeki ürünler/)).toBeVisible()
  await clickIn('SMS', 'Tekrar dene')
  await waitFor(() => expect(sms.queryByText(/SMS değiştirilemedi/)).not.toBeInTheDocument())
})

test('SMS length includes the opt-out text and letters outside the GSM alphabet', () => {
  expect(smsSize('a'.repeat(147), ' RET yaz 1234')).toEqual({ characters: 160, limit: 160, parts: 1 })
  expect(smsSize('ş'.repeat(147), ' RET yaz 1234').parts).toBe(3)
  expect(smsSize('€'.repeat(80), ' RET yaz 1234').parts).toBe(2)
})

test('HTML in a message stays text; the variable shows a sample name', async () => {
  await open('uyarilar', 2)
  expect((await card('Email')).getByText(/<img src=x/)).toHaveTextContent(/<b>Merhaba<\/b> Elif/)
  expect(document.querySelector('main img')).toBeNull()
})

test('review shows the numbers, the final texts and every warning', async () => {
  await open('uyarilar', 3)
  const review = within(await screen.findByRole('region', { name: 'Kontrol' }))
  for (const text of [
    /bütün müşterilere gidiyor/,
    /Uygulanamayan koşul: Kedisi olan müşteriler/,
    /7 kapalı telefon ve 12 kapalı email adresi de denenecek/,
    /SMS metnindeki indirim/,
    /3\.000 SMS ve 5\.000 email/,
    /6\.200 farklı kişi/,
    /RET yaz 1234/,
    /aboneliğini buradan kapatabilirsin/,
  ])
    expect(await review.findByText(text)).toBeVisible()
})

test('double clicking to the review never launches; the dialog starts on cancel', async () => {
  const { user } = await open('kapali-adresler', 2)
  // The launch button takes the place of the clicked one, so the second click lands on it.
  await user.click(await button('Kontrole geç'))
  await user.click(screen.getByRole('button', { name: 'Gönderimi başlat' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent(/3\.000 SMS ve 5\.000 email gönderilsin mi/)
  await waitFor(() => expect(within(dialog).getByRole('button', { name: 'Vazgeç' })).toHaveFocus())
  await user.keyboard('{Enter}')
  await dialogGone()
  expect(changes()).toEqual([])
})

test('a double click on send launches once', async () => {
  const { click } = await open('kapali-adresler', 3)
  await click('Gönderimi başlat')
  const send = await button('Gönder')
  send.click()
  send.click()
  await screen.findByRole('heading', { name: 'Alıcılar hazırlanıyor' })
  expect(changes()).toEqual(['POST /launch'])
})

test('launching an outdated campaign asks again', async () => {
  const { click } = await open('eski-version', 3)
  await click('Gönderimi başlat')
  await click('Gönder')
  expect(await screen.findByRole('alert')).toHaveTextContent(/bu arada değişti/)
  await dialogGone()
  await screen.findByText('Diğer sekmede yazılan konu')
  expect(changes()).toEqual(['POST /launch'])
  await click('Gönderimi başlat')
  await click('Gönder')
  await screen.findByRole('heading', { name: 'Alıcılar hazırlanıyor' })
})

test('a change while the dialog is open closes it', async () => {
  const { click } = await open('baska-sekme', 3)
  await click('Gönderimi başlat')
  await screen.findByRole('alertdialog')
  expect(await screen.findByRole('alert', {}, { timeout: 12_000 })).toHaveTextContent(
    /yeniden kontrol et/,
  )
  await dialogGone()
  expect(changes()).toEqual([])
})

test('a lost launch answer shows what really happened, without a second launch', async () => {
  const { click } = await open('baslatma-yaniti-kayboldu', 3)
  await click('Gönderimi başlat')
  await click('Gönder')
  await screen.findByRole('heading', { name: 'Alıcılar hazırlanıyor' })
  expect(changes()).toEqual(['POST /launch'])
})

test('a launch that never arrived is reported and not repeated', async () => {
  const { click } = await open('kapali-adresler', 3)
  server.use(http.post('/api/campaigns/:id/launch', () => HttpResponse.error()))
  await click('Gönderimi başlat')
  await click('Gönder')
  expect(await screen.findByRole('alert')).toHaveTextContent(/başlamamış görünüyor/)
  expect(changes()).toEqual(['POST /launch'])
})
