import { screen } from '@testing-library/react'
import type * as z from 'zod'
import { expect, test } from 'vitest'
import { meta } from '@/mocks/fixtures'
import type { ScenarioName } from '@/mocks/scenarios'
import { button, card, play, sent, showApp } from '@/test/app'
import { Campaign, CampaignList, ErrorBody, Meta } from './schema'

// Go reads the same files (D60): requests are written here, responses come from Go.
type Files = Record<string, unknown>
const requests: Files = import.meta.glob('../../../backend/internal/contract/testdata/api/requests/*.json', {
  eager: true,
  import: 'default',
})
const responses: Files = import.meta.glob(
  '../../../backend/internal/contract/testdata/api/responses/*.json',
  { eager: true, import: 'default' },
)
const nameOf = (path: string) => path.split('/').at(-1)!.replace('.json', '')
const byName = (files: Files) =>
  Object.entries(files).map(([path, body]) => [nameOf(path), body] as const)

type User = ReturnType<typeof showApp>['user']
type Send = { scenario: ScenarioName; from?: string; act: (user: User) => Promise<void> }

const click = async (user: User, name: string) => user.click(await button(name))
const clickIn = async (user: User, where: 'SMS' | 'Email' | 'Kitle', name: string) =>
  user.click((await card(where)).getByRole('button', { name }))
async function edit(user: User, where: 'SMS' | 'Email', texts: Record<string, string>) {
  await click(user, 'Mesajlara geç')
  await clickIn(user, where, 'Elle düzelt')
  for (const [label, text] of Object.entries(texts)) {
    const box = (await card(where)).getByLabelText(label)
    await user.clear(box)
    await user.click(box)
    await user.paste(text)
  }
  await clickIn(user, where, 'Kaydet')
}

/** What the marketer does to send each request. */
const sends: Record<string, Send> = {
  create: {
    scenario: 'sorunsuz-yazim',
    from: '/',
    async act(user) {
      await click(user, meta.example_prompts[0]!.title)
      await click(user, 'Kampanyayı hazırla')
    },
  },
  'acknowledge-unsupported': {
    scenario: 'desteklenmeyen-kosul',
    act: (user) => click(user, 'Bu koşul olmadan devam et'),
  },
  audience: {
    scenario: 'kapali-adresler',
    act: async (user) =>
      user.click(await screen.findByRole('switch', { name: 'Kapalı adresleri de dene' })),
  },
  'audience-revise': {
    scenario: 'kapali-adresler',
    async act(user) {
      await clickIn(user, 'Kitle', 'Düzenleme iste')
      await clickIn(user, 'Kitle', meta.example_instructions.audience[0]!)
      await clickIn(user, 'Kitle', 'Gönder')
    },
  },
  channels: {
    scenario: 'kapali-adresler',
    async act(user) {
      await click(user, 'Mesajlara geç')
      await user.click(screen.getByRole('switch', { name: 'SMS kanalı' }))
    },
  },
  'content-generate': {
    scenario: 'eksik-metin',
    act: (user) => clickIn(user, 'SMS', 'Metni üret'),
  },
  'content-revise': {
    scenario: 'kapali-adresler',
    async act(user) {
      await click(user, 'Mesajlara geç')
      await clickIn(user, 'SMS', 'Düzenleme iste')
      await clickIn(user, 'SMS', meta.example_instructions.sms[0]!)
      await clickIn(user, 'SMS', 'Gönder')
    },
  },
  'content-sms': {
    scenario: 'kapali-adresler',
    act: (user) => edit(user, 'SMS', { 'SMS metni': 'Bu hafta %15 indirim: magaza.example/sepet' }),
  },
  'content-email': {
    scenario: 'kapali-adresler',
    act: (user) =>
      edit(user, 'Email', {
        Başlık: 'Sepetin seni bekliyor',
        Metin: 'Merhaba {{first_name}}, ürünlerini ayırdık.\n\nİndirim pazar günü bitiyor.',
      }),
  },
  retry: { scenario: 'icerik-hatasi', act: (user) => click(user, 'Tekrar dene') },
  launch: {
    scenario: 'kapali-adresler',
    async act(user) {
      await click(user, 'Mesajlara geç')
      await click(user, 'Kontrole geç')
      await click(user, 'Gönderimi başlat')
      await click(user, 'Gönder')
    },
  },
  cancel: {
    scenario: 'suruyor',
    async act(user) {
      await click(user, 'İptal et: SMS')
      await click(user, 'İptal et')
    },
  },
}

test('every example request is sent by this screen', () => {
  expect(byName(requests).map(([name]) => name).sort()).toEqual(Object.keys(sends).sort())
})

test.each(byName(requests))('request: %s', async (name, example) => {
  const { scenario, from, act } = sends[name]!
  play(scenario)
  const { user } = showApp(from)
  await screen.findByRole('heading', { level: 1 })
  await act(user)
  await expect.poll(() => sent.map(({ body }) => body)).toEqual([example])
})

const schemas: [prefix: string, z.ZodType][] = [
  ['campaigns', CampaignList],
  ['campaign-', Campaign],
  ['meta-', Meta],
  ['error-', ErrorBody],
]

if (Object.keys(responses).length === 0) test.todo('responses: Go has written no examples yet')
else
  test.each(byName(responses))('response: %s', (name, example) => {
    const schema = schemas.find(([prefix]) => name.startsWith(prefix))?.[1]
    // Unknown fields are dropped while parsing, so a difference means the two sides disagree.
    expect(schema?.parse(example)).toEqual(example)
  })
