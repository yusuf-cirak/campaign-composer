import { expect, test } from 'vitest'
import { Campaign, CampaignList, Meta } from '@/api/schema'
import { campaign, campaignList, meta } from './fixtures'
import { applies, type Change, respond } from './respond'
import { type Scenario, scenarios } from './scenarios'
import type { Step } from './steps'

test.each(Object.entries<Scenario>(scenarios))('%s matches the contract', (_, scenario) => {
  const states = scenario.steps().flatMap((step) => (step.do === 'state' ? [step.state] : []))
  expect(states.length).toBeGreaterThan(0)
  for (const state of states) {
    Campaign.parse(state)
    for (const { channel, delivery } of state.channels) {
      if (!delivery) continue
      const total = Object.values(delivery.counts).reduce((sum, n) => sum + n, 0)
      expect(total, channel).toBe(delivery.target)
    }
  }
})

test('list and meta match the contract', () => {
  CampaignList.parse(campaignList(100))
  Meta.parse(meta)
})

test('sending, stopping, continuing and finishing never lose a person', () => {
  const start = Date.now()
  const states = (steps: Step[]) => steps.flatMap((s) => (s.do === 'state' ? [s.state] : []))
  const all: Campaign[] = []
  let now = campaign('ready')
  const go = (change: Change, keep?: number) => {
    const next = states(respond(now, change, start)).slice(0, keep)
    all.push(...next)
    now = next.at(-1) ?? now
  }
  go({ name: 'launch' }, 12)
  go({ name: 'pause', channel: 'sms' }, 5)
  const paused_at = now.channels[0]?.delivery?.pause?.paused_at ?? ''
  expect(applies(now, { name: 'resume', channel: 'sms', paused_at: 'older' })).toBe(false)
  go({ name: 'resume', channel: 'sms', paused_at }, 5)
  go({ name: 'pause', channel: 'sms' }, 2)
  go({ name: 'finish', channel: 'sms', paused_at })
  for (const { channels } of all)
    for (const { delivery } of channels)
      if (delivery)
        expect(Object.values(delivery.counts).reduce((sum, n) => sum + n, 0)).toBe(delivery.target)
  expect(now.status).toBe('completed')
  expect(now.channels.map((c) => c.delivery?.counts.awaiting)).toEqual([0, 0])
})
