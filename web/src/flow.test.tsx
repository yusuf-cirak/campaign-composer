import { createBrowserHistory } from '@tanstack/react-router'
import { screen, waitFor, within } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'
import { expect, onTestFinished, test } from 'vitest'
import { button, card, play, showApp } from '@/test/app'

/** Presses Tab until the control with this name has the focus. */
async function tabTo(user: UserEvent, name: string) {
  for (let i = 0; i < 40; i++) {
    const el = document.activeElement
    if (el?.matches('button, a, textarea') && (el.textContent === name || el.id === name)) return
    await user.tab()
  }
  throw new Error(`Tab never reached "${name}"`)
}

test('from request to launch and stop with the keyboard alone', async () => {
  play('sorunsuz-yazim')
  const { user } = showApp('/')
  const press = async (name: string) => {
    await tabTo(user, name)
    await user.keyboard('{Enter}')
  }
  const dialogOnCancel = async () => {
    const dialog = within(await screen.findByRole('alertdialog'))
    await waitFor(() => expect(dialog.getByRole('button', { name: 'Vazgeç' })).toHaveFocus())
  }
  const dialogCloses = () =>
    waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

  await screen.findByRole('textbox')
  await press('Terk edilen sepet')
  expect(screen.getByRole('textbox')).toHaveFocus()
  await press('Kampanyayı hazırla')

  const next = await button('Kitleyi kontrol et')
  await waitFor(() => expect(next).toBeEnabled(), { timeout: 20_000 })
  await press('Kitleyi kontrol et')
  expect(await screen.findByRole('group', { name: '1. adım' })).toHaveFocus()
  await press('Mesajlara geç')

  await press('Elle düzelt')
  const text = await screen.findByRole('textbox', { name: 'SMS metni' })
  expect(text).toHaveFocus()
  await user.keyboard('{Control>}a{/Control}Bu hafta %15 indirim: magaza.example/sepet')
  await press('Kaydet')
  await waitFor(() => expect(text).not.toBeInTheDocument())
  await press('Kontrole geç')
  await press('Gönderimi başlat')
  await dialogOnCancel()
  await press('Gönder')

  await waitFor(() => expect(screen.getByRole('heading', { level: 1 })).toHaveFocus())
  await button("SMS'i durdur")
  await press("SMS'i durdur")
  await dialogOnCancel()
  await press('Durdur')
  await screen.findByText("SMS'i durdurdun.")
  await dialogCloses()
  await press('Bitir')
  await dialogOnCancel()
  await press('Bitir')
  await dialogCloses()
  await screen.findByText('Sen bitirdin')
}, 60_000)

test('codes and lengths the screen did not expect are shown, not dropped', async () => {
  play('en-kotu-veri')
  const { user } = showApp()
  expect(await screen.findByText('Ulaşılamayan adres')).toBeVisible()
  await user.click(await button('Mesajlara geç'))
  const email = await card('Email')
  expect(email.getByText(/^Düğme şu adresi açar: https:.*yaz_sonu_sepet_hatirlatma$/)).toBeVisible()
  expect(email.getByText('Email metni kurallara uymuyor.')).toBeVisible()
})

test('leaving with an unsaved text asks first', async () => {
  // Only the browser's own history hears that the tab is about to close.
  const before = location.href
  window.history.pushState(null, '', '/campaigns/demo')
  onTestFinished(() => window.history.replaceState(null, '', before))
  play('uyarilar')
  const { router, user } = showApp('/campaigns/demo', createBrowserHistory())
  await user.click(await button('Mesajlara geç'))
  await user.click((await card('SMS')).getByRole('button', { name: 'Elle düzelt' }))
  const unload = () => {
    const event = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(event)
    return event.defaultPrevented
  }
  expect(unload()).toBe(false)
  const text = screen.getByRole('textbox', { name: 'SMS metni' })
  await user.clear(text)
  await user.type(text, 'Yeni metin')
  expect(unload()).toBe(true)

  await user.click(screen.getByRole('link', { name: 'Kampanyalar' }))
  const dialog = within(await screen.findByRole('alertdialog'))
  await waitFor(() => expect(dialog.getByRole('button', { name: 'Sayfada kal' })).toHaveFocus())
  await user.keyboard('{Enter}')
  await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  expect(text).toHaveValue('Yeni metin')
  expect(router.state.location.pathname).toBe('/campaigns/demo')

  await user.click(screen.getByRole('link', { name: 'Kampanyalar' }))
  await user.click(await button('Sil ve çık'))
  expect(await screen.findByRole('textbox', { name: /Kime, ne göndermek/ })).toBeVisible()
})
