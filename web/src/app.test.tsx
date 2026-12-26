import { screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, expect, test, vi } from 'vitest'
import { play, showApp } from '@/test/app'
import { server } from '@/test/server'

afterEach(() => {
  vi.restoreAllMocks()
})

test('home lists campaigns and shows the mode', async () => {
  play('suruyor')
  showApp('/')
  expect(await screen.findByText('Test modu')).toBeVisible()
  expect(await screen.findByText('Karar bekliyor')).toBeVisible()
})

test('campaign page follows the stream', async () => {
  play('yarida-kalan')
  showApp()
  expect(
    await screen.findByText(/Yazım yarıda kaldı, baştan yazılıyor/, {}, { timeout: 8_000 }),
  ).toBeVisible()
})

test('unknown address and unknown campaign have their own messages', async () => {
  play('suruyor')
  const { unmount } = showApp('/yok')
  expect(await screen.findByText('Sayfa bulunamadı')).toBeVisible()
  unmount()
  showApp('/campaigns/baska')
  expect(await screen.findByText('Kampanya bulunamadı')).toBeVisible()
})

test('a response outside the contract shows an error instead of wrong data', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  play('suruyor')
  server.use(http.get('/api/campaigns/:id', () => HttpResponse.json({ id: 'demo' })))
  showApp()
  expect(await screen.findByText('Sayfa açılamadı')).toBeVisible()
})

test('a server that is down shows loading, then an error inside the page layout', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  server.use(
    http.get('/api/meta', () => new HttpResponse(null, { status: 502 })),
    http.get('/api/campaigns/:id', () => new HttpResponse(null, { status: 502 })),
  )
  showApp()
  expect(await screen.findByText('Yükleniyor…')).toBeVisible()
  const main = within(screen.getByRole('main'))
  expect(await main.findByText('Sayfa açılamadı', {}, { timeout: 8_000 })).toBeVisible()
})
