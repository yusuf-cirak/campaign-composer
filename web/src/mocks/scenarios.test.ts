import { expect, test } from 'vitest'
import { Campaign, CampaignList, Meta } from '@/api/schema'
import { campaignList, meta } from './fixtures'
import { type Scenario, scenarios } from './scenarios'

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
