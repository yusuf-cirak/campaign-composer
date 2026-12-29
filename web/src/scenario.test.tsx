import { screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { sse } from 'msw/sse'
import { expect, test } from 'vitest'
import { RunList, RunOrSeries, ScenarioMeta } from '@/api/scenario'
import { button, sent, showApp } from '@/test/app'
import { answers, requests } from '@/test/scenario-examples'
import { server } from '@/test/server'

type Example = Record<string, unknown>
const example = (name: string) => answers[name] as Example

type Backend = { meta?: string; run?: Example | string; runs?: unknown }
function open(path: string, { meta = 'meta', run = 'run-sending', runs = answers.runs }: Backend = {}) {
  const state = typeof run === 'string' ? example(run) : run
  const clients = new Set<(state: Example) => void>()
  server.use(
    http.get('/api/meta', () => HttpResponse.json({ code: 'internal' }, { status: 500 })),
    http.get('/api/campaigns', () => HttpResponse.json([])),
    http.get('/api/scenario/meta', () => HttpResponse.json(example(meta))),
    http.get('/api/scenario/runs', () => HttpResponse.json(runs as Example[])),
    http.post('/api/scenario/runs', () => HttpResponse.json(state, { status: 201 })),
    http.post('/api/scenario/runs/:id/stop', () => HttpResponse.json(state)),
    http.get('/api/scenario/runs/:id', () => HttpResponse.json(state)),
    sse<{ state: string }>('/api/scenario/runs/:id/events', ({ client }) => {
      const send = (next: Example) => client.send({ event: 'state', data: JSON.stringify(next) })
      clients.add(send)
      send(state)
    }),
  )
  const push = (next: Example) => clients.forEach((send) => send(next))
  return { ...showApp(path), push }
}
const row = async (name: string) => within(await screen.findByRole('listitem', { name }))
const RUN = '/scenario?run=01990000-0000-7000-8000-000000000002'

test('every answer of the runner fits the schema', () => {
  for (const [name, answer] of Object.entries(answers)) {
    if (['conflicts', 'promised', 'outcomes'].includes(name)) continue
    const schema = name.startsWith('meta') ? ScenarioMeta : name === 'runs' ? RunList : RunOrSeries
    expect(schema.safeParse(answer).error, name).toBeUndefined()
  }
  expect(RunOrSeries.parse(answers['series-playing'])).toHaveProperty('current.numbers')
})

test('a preset places its faults, and a change makes it the own scenario', async () => {
  const { user } = open('/')
  await user.click(await screen.findByRole('link', { name: 'Senaryo modu' }))
  const preset = await screen.findByLabelText('Hazır senaryo')
  await user.selectOptions(preset, 'Kararsız provider')
  expect(preset).toHaveDisplayValue('Kararsız provider')
  const blocks = (await row('SMS')).getAllByRole('button')
  expect(blocks.length).toBeGreaterThan(1)
  const promises = within(screen.getByRole('region', { name: 'Denetlenecek sözler' }))
  expect(promises.getByText('Kimse kaybolmaz')).toBeVisible()

  await user.click(blocks[1]!)
  await user.selectOptions(await screen.findByLabelText('Başlangıç'), '2 dk sonra')
  expect(preset).toHaveDisplayValue('Kendi senaryom')
})

test('faults that clash are marked and the run cannot start', async () => {
  const { user } = open('/scenario')
  await user.selectOptions(await screen.findByLabelText('Hazır senaryo'), 'Boş senaryo')
  for (const kind of ["Provider'a ulaşılamıyor", 'Provider yanıt vermiyor']) {
    await user.click(await button('SMS: arıza ekle'))
    const items = await screen.findAllByRole('menuitem')
    const title = example('meta').faults as { kind: string; title: string }[]
    const wanted = title.find((f) => f.kind === (kind.includes('ulaş') ? 'unreachable' : 'unavailable'))!
    await user.click(items.find((item) => item.textContent === wanted.title)!)
  }
  expect((await screen.findAllByRole('img', { name: 'Çakışıyor' })).length).toBe(3) // one of them is on both channels
  expect(screen.getAllByRole('alert')[0]).toHaveTextContent(/ile çakışıyor.*Sürelerini ayır/)
  expect(await button('Koşuyu başlat')).toBeDisabled()

  await user.click(await button('Arızayı kaldır'))
  expect(await button('Koşuyu başlat')).toBeEnabled()
})

test('a fault of the AI closes the rows of the sending', async () => {
  const { user } = open('/scenario')
  await user.selectOptions(await screen.findByLabelText('Hazır senaryo'), 'AI hatası')
  for (const name of ['SMS', 'Email', 'Webhook']) {
    const lane = await row(name)
    expect(lane.getByText(/AI koşusunda mesaj gönderilmez/)).toBeVisible()
    expect(lane.getByRole('button')).toBeDisabled()
  }
  expect(screen.getByText('Kampanya hazır hale gelir')).toBeVisible()
})

test('the screen sends what the runner reads, and the keyboard is enough', async () => {
  const { user, router } = open('/scenario')
  await user.selectOptions(await screen.findByLabelText('Hazır senaryo'), 'Reddedilen metin')
  ;(await button('Koşuyu başlat')).focus()
  await user.keyboard('{Enter}')
  await waitFor(() => expect(router.state.location.search).toEqual({ run: example('run-sending').id }))
  const uuid = expect.stringMatching(/^[0-9a-f]{8}-[0-9a-f]{4}-7/)
  expect(sent[0]).toMatchObject({ method: 'POST', path: '/api/scenario/runs' })
  expect(sent[0]!.body).toEqual({ ...(requests.preset as object), id: uuid })
  await waitFor(() => expect(screen.getByRole('heading', { level: 1 })).toHaveFocus())
})

test('an own scenario is built with the keyboard alone', async () => {
  const { user } = open('/scenario')
  await user.selectOptions(await screen.findByLabelText('Hazır senaryo'), 'Boş senaryo')
  ;(await button('Worker: arıza ekle')).focus()
  await user.keyboard('{Enter}')
  await screen.findByRole('menu')
  await user.keyboard('{Enter}')
  await user.selectOptions(await screen.findByLabelText('Ölen worker'), '2')
  await user.selectOptions(screen.getByLabelText('Kanal'), 'SMS')
  ;(await button('Koşuyu başlat')).focus()
  await user.keyboard('{Enter}')
  await waitFor(() => expect(sent).toHaveLength(1))
  const { faults } = requests.own as { faults: object[] }
  expect(sent[0]!.body).toMatchObject({ faults: [{ ...faults[1], id: 'f1' }] })
})

test('a run in progress shows services, numbers, events and what it waits for', async () => {
  const { user, push } = open(RUN)
  expect(await screen.findByRole('heading', { name: 'Kesintide ölen worker' })).toBeVisible()
  expect(screen.getByText('Gönderim sürüyor')).toHaveRole('status')
  expect(screen.getByText(/son arızadan en geç 8 dakika sonra/)).toBeVisible()
  expect((await row('Worker')).getByText('1/3')).toBeVisible()
  expect((await row('Postgres')).getByText('Açılıyor')).toBeVisible()
  expect((await row('SMS')).getByText(/400 teslim, 100 sonuç bekliyor/)).toBeVisible()
  expect((await row('Email')).getByText('Gönderim durdu.')).toBeVisible()
  const events = within(screen.getByRole('region', { name: 'Olaylar' }))
  expect(events.getAllByText('worker kapandı')).toHaveLength(2)
  expect(screen.getByText(/Postgres kapalı\. Sayılar .* itibarıyla/)).toBeVisible()

  // The last fault is over, so the promise about time starts to run.
  const state = example('run-sending')
  push({ ...state, server_time: '2026-03-04T09:31:24Z' })
  expect((await screen.findAllByText(/Bekleniyor: 1\d sn, sınır 2 dk 30 sn/)).length).toBe(1)

  await user.click(await button('Durdur'))
  await waitFor(() => expect(sent[0]?.path).toMatch(/\/stop$/))
  expect(await button('Durduruluyor…')).toBeDisabled()
})

test('a dead api does not stop the screen, which says why the campaign page lost its connection', async () => {
  const state = structuredClone(example('run-sending')) as { services: { service: string; is_running: boolean }[] }
  for (const service of state.services) if (service.service === 'api') service.is_running = false
  const { push } = open(RUN, { run: state })
  expect(await screen.findByText(/api kapalı.*"Bağlantı koptu, yeniden bağlanılıyor"/)).toBeVisible()
  expect((await row('api')).getByText('Kapalı')).toBeVisible()
  push({ ...example('run-sending'), server_time: '2026-03-04T09:30:50Z' })
  expect(await (await row('api')).findByText('Çalışıyor')).toBeVisible()
})

test('the result names the broken promise first and shows the proof of each', async () => {
  const { user } = open(RUN, { run: 'run-ended' })
  expect(await screen.findByRole('heading', { name: '1 söz bozuldu' })).toBeVisible()
  const list = within(screen.getByRole('region', { name: 'Sözler' }))
  const [first] = list.getAllByRole('listitem')
  expect(first).toHaveTextContent('Kimse kaybolmaz')
  expect(first).toHaveTextContent('Bozuldu. 7.999 kişi denetlendi, 1 tanesinde bozuldu.')
  expect(first).toHaveTextContent('Kişiler tek tek eşleştirilir')
  await user.click(within(first!).getByText("kişinin sonu yok veya provider'ın kaydıyla çelişiyor"))
  const people = within(await within(first!).findByRole('region', { name: /^1 kişinin sonu yok/ }))
  expect(people.getByText(/^gönderim 01990000-/)).toBeVisible()
  expect(people.getByText('Provider mesajı kabul etti, kişiye ulaştı')).toBeVisible()
  // An empty bad group is told, because it is what the promise is about.
  expect(first).toHaveTextContent("0kişi provider'da var, bizde yok")

  const received = within(screen.getByRole('table'))
  expect(received.getByRole('row', { name: /^SMS 40 kişi 2\.948 kişi 12 kişi/ })).toBeVisible()
  const events = within(screen.getByRole('region', { name: 'Olaylar' }))
  expect(events.getByText(/^Kimse kaybolmaz: bozuldu\. 1 kişinin sonu yok.*7\.908 kişiye mesaj ulaştı/)).toBeVisible()
  for (const name of ['Tutuldu.', 'Denenmedi.', 'Bilinen sınır.'])
    expect(list.getAllByText(name)[0]).toBeVisible()
  expect(screen.getByRole('link', { name: 'Kampanyayı aç' })).toHaveAttribute('href', expect.stringContaining('/campaigns/'))
  const grafana = screen.getByRole('link', { name: /Grafana/ })
  expect(grafana).toHaveAttribute('href', expect.stringMatching(/:3000\/d\/scc-system\?from=\d+&to=\d+$/))
  expect(screen.getByRole('link', { name: 'Yeni koşu' })).toHaveAttribute('href', '/scenario')
})

test('a run that was cut short says why', async () => {
  open(RUN, { run: 'run-stopped' })
  expect(await screen.findByRole('heading', { name: 'Koşu yarıda kaldı' })).toBeVisible()
  expect(screen.getByText(/Provider koşu sırasında yeniden başladı/)).toBeVisible()
  expect(screen.getByText(/sözler denetlenmedi/)).toBeVisible()
})

test('without Docker the commands can be copied, and the blocker is named', async () => {
  const { user } = open('/scenario', { meta: 'meta-blocked' })
  expect(await screen.findByText('Servis öldüren arızalar seçilemiyor')).toBeVisible()
  await user.click(await button(/Windows komutu/))
  expect(await navigator.clipboard.readText()).toContain('$env:SCC_DOCKER_SOCKET')
  expect(await screen.findByText('Kopyalandı', { exact: false })).toBeVisible()
  await user.click(await button(/Mac ve Linux komutu/))
  expect(await navigator.clipboard.readText()).toMatch(/^SCC_DOCKER_SOCKET=/)
  expect(await button('Worker: arıza ekle')).toBeDisabled()
  expect(screen.getByRole('option', { name: 'Valkey ölümü' })).toBeDisabled()
  expect(screen.getByText('Başka bir kampanya sürüyor')).toBeVisible()
  expect(await button('Koşuyu başlat')).toBeDisabled()
  expect(screen.getByText(/başka kampanyalar da arızalardan etkilenir/)).toBeVisible()
})

test('all presets start with their count and time, and show how far they are', async () => {
  const { user } = open('/scenario', { run: 'series-playing' })
  expect(await screen.findByText(/^25 hazır senaryo sırayla, yaklaşık 48 dk\.$/)).toBeVisible()
  await user.click(await button('Hepsini çalıştır'))
  expect(await screen.findByRole('heading', { name: 'Hepsi çalışıyor: 3 / 25' })).toBeVisible()
  expect(sent[0]!.body).toEqual({ ...(requests.all as object), id: expect.any(String) })
  expect(screen.getByText(/^Yaklaşık \d+ dk kaldı$/)).toBeVisible()
  expect(screen.getByRole('heading', { name: 'Süren koşu: Kesintide ölen worker' })).toBeVisible()
  expect(await button('Durdur')).toBeEnabled()
})

test('a series waits for other campaigns and says so', async () => {
  open(RUN, { run: 'series-waiting' })
  expect(await screen.findByText(/Başka bir kampanya sürüyor\. Bitince sıradaki koşu başlar/)).toHaveRole('status')
})

test('the history is one line per series, which opens to its runs', async () => {
  open('/scenario')
  const history = within(await screen.findByRole('region', { name: 'Geçmiş koşular' }))
  const [single, series] = history.getAllByRole('listitem')
  expect(single).toHaveTextContent('Bozuldu')
  expect(series).toHaveTextContent('Hepsi')
  expect(series).toHaveTextContent('1 denenmedi, 1 tutuldu')
})

test('a finished series lists its runs', async () => {
  open(RUN, { run: 'series-ended' })
  expect(await screen.findByRole('heading', { name: /^2 koşu: 1 denenmedi, 1 tutuldu$/ })).toBeVisible()
  const runs = within(screen.getByRole('region', { name: 'Biten koşular' }))
  expect(runs.getByRole('link', { name: 'AI hatası' })).toHaveAttribute('href', expect.stringContaining('run='))
})
