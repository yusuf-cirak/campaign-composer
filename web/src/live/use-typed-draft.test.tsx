import { expect, test } from 'vitest'
import { renderHook } from 'vitest-browser-react'
import type { CampaignDraft } from './use-campaign-live'
import { useTypedDraft } from './use-typed-draft'

const text = 'Merhaba '.repeat(20)

test('new text is typed, replayed text is shown at once', async () => {
  const start: CampaignDraft = { run: 1, fields: { 'sms.text': text }, replayed: text.length }
  const { result, rerender } = await renderHook(
    (draft?: CampaignDraft) => useTypedDraft(draft ?? start),
    { initialProps: start },
  )
  expect(result.current?.['sms.text']).toBe(text)

  await rerender({ ...start, fields: { 'sms.text': text, 'email.subject': text } })
  expect(result.current?.['email.subject'] ?? '').not.toBe(text)
  await expect.poll(() => result.current?.['email.subject']).toBe(text)
})

test('a new run starts from nothing', async () => {
  const start: CampaignDraft = { run: 1, fields: { 'sms.text': text }, replayed: text.length }
  const { result, rerender } = await renderHook(
    (draft?: CampaignDraft) => useTypedDraft(draft ?? start),
    { initialProps: start },
  )
  await rerender({ run: 2, fields: {}, replayed: 0 })
  expect(result.current).toEqual({})
})
