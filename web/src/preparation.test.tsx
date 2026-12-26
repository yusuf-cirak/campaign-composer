import { screen, waitFor, within } from '@testing-library/react'
import { expect, test } from 'vitest'
import { meta } from '@/mocks/fixtures'
import { button, card, play, sent, showApp } from '@/test/app'

const example = meta.example_prompts[0]!
const caret = () => document.querySelector('main [data-caret]')
const nextFrame = () => new Promise(requestAnimationFrame)

test('an example fills the box without sending it', async () => {
  play('sorunsuz-yazim')
  const { user } = showApp('/')
  await user.click(await button(example.title))
  expect(screen.getByRole('textbox')).toHaveValue(example.text)
  expect(sent).toEqual([])
})

test('test mode keeps text that is not an example and explains why', async () => {
  play('sorunsuz-yazim')
  const { user } = showApp('/')
  await user.type(await screen.findByRole('textbox'), 'Herkese merhaba de')
  await user.click(await button('Kampanyayı hazırla'))
  expect(await screen.findByRole('alert')).toHaveTextContent(/yalnızca örnekler/)
  expect(screen.getByRole('textbox')).toHaveValue('Herkese merhaba de')
})

test('a double click creates one campaign', async () => {
  play('sorunsuz-yazim')
  const { router, user } = showApp('/')
  await user.click(await button(example.title))
  const send = await button('Kampanyayı hazırla')
  send.click()
  send.click()
  await card('Kitle')
  expect(sent).toHaveLength(1)
  expect(router.state.location.pathname).toBe(`/campaigns/${sent[0]?.key}`)
})

test('trying again after a lost answer sends the same key', async () => {
  play('yanit-kayboldu')
  const { router, user } = showApp('/')
  await user.click(await button(example.title))
  await user.click(await button('Kampanyayı hazırla'))
  expect(await screen.findByRole('alert')).toHaveTextContent(/iki kez yapılmaz/)
  await user.click(await button('Kampanyayı hazırla'))
  await card('Kitle')
  expect(sent).toHaveLength(2)
  expect(sent[1]?.key).toBe(sent[0]?.key)
  expect(router.state.location.pathname).toBe(`/campaigns/${sent[0]?.key}`)
})

test('history puts waiting decisions first and says when it is empty', async () => {
  play('uzun-gecmis')
  const { unmount } = showApp('/')
  const rows = await screen.findAllByRole('listitem')
  expect(rows[0]).toHaveTextContent(/^Karar bekliyor/)
  expect(rows).toHaveLength(100)
  unmount()
  play('bos-gecmis')
  showApp('/')
  expect(await screen.findByText(/Henüz kampanyan yok/)).toBeVisible()
})

test('text written before the page opened appears at once', async () => {
  // Started long enough ago for the SMS to be complete and the email under way.
  play('sorunsuz-yazim', Date.now() - 3_800)
  showApp()
  await waitFor(() => expect(caret()).not.toBeNull())
  expect(screen.getByRole('region', { name: 'SMS' })).toHaveTextContent('magaza.example/sepet')
})

test('an interrupted text is removed and announced', async () => {
  play('yarida-kalan')
  showApp()
  const sms = await screen.findByRole('region', { name: 'SMS' })
  await waitFor(() => expect(sms).toHaveTextContent(/Sepetindeki/))
  await waitFor(() =>
    expect(screen.getByRole('status')).toHaveTextContent(/Yazım yarıda kaldı, baştan yazılıyor/),
  )
  await screen.findByText('Metinler hazır.', {}, { timeout: 15_000 })
  expect(sms.textContent?.match(/Sepetindeki/g)).toHaveLength(1)
})

test('texts wait until the unsupported condition is accepted', async () => {
  play('desteklenmeyen-kosul')
  const { user } = showApp()
  const accept = await button('Bu koşul olmadan devam et')
  expect(screen.getAllByText(/Kitle onayını bekliyor/)).toHaveLength(2)
  await user.click(accept)
  expect(await screen.findByText(/SMS yazılıyor/)).toBeVisible()
  expect(await screen.findByText('Bu koşul olmadan devam ediyorsun.')).toBeVisible()
  expect(sent.map(({ path }) => path)).toEqual(['/api/campaigns/demo/acknowledge-unsupported'])
})

test('a rejected request shows the reason and opens the box with its text', async () => {
  play('reddedilen')
  const { user } = showApp()
  expect(await screen.findByText('Bu istek bir pazarlama kampanyası değil.')).toBeVisible()
  await user.click(screen.getByRole('link', { name: 'İsteği düzenle' }))
  expect(await screen.findByRole('textbox')).toHaveValue('Bana bir makarna tarifi ver.')
})

test('a failed audience shows the reason and is retried on the same campaign', async () => {
  play('kural-hatasi')
  const { router, user } = showApp()
  expect(await screen.findByText(/AI servisi yanıt vermedi/)).toBeVisible()
  await user.click(await button('Tekrar dene'))
  expect(await screen.findByText('İstek okunuyor.')).toBeVisible()
  expect(router.state.location.pathname).toBe('/campaigns/demo')
})

test('failed texts offer a single retry', async () => {
  play('icerik-hatasi')
  const { user } = showApp()
  // findByRole fails when there are two.
  await user.click(await button('Tekrar dene'))
  expect(await screen.findByText(/SMS yazılıyor/)).toBeVisible()
})

test('a failed recipient list says nothing was sent and offers a new campaign', async () => {
  play('alici-hatasi')
  showApp()
  expect(await screen.findByText(/Hiç mesaj gitmedi/)).toBeVisible()
  expect(screen.getByRole('link', { name: 'Bu istekle yeni kampanya' })).toBeVisible()
})

test('screen readers hear milestones, not letters', async () => {
  play('sorunsuz-yazim')
  showApp()
  const main = within(await screen.findByRole('main'))
  const heard: string[] = []
  while (!main.queryByText('Metinler hazır.')) {
    const live = [...document.querySelectorAll('main :is([role=status],[role=alert],[aria-live])')]
    const text = live.map((element) => element.textContent).join('|')
    if (text && heard.at(-1) !== text) heard.push(text)
    await nextFrame()
  }
  expect(heard).toEqual(['İstek okunuyor.', 'SMS yazılıyor.', 'Email yazılıyor.'])
})
