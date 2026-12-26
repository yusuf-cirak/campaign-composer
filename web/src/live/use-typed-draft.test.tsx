import { renderHook, waitFor } from '@testing-library/react'
import { expect, test } from 'vitest'
import type { CampaignDraft } from './use-campaign-live'
import { useTypedDraft } from './use-typed-draft'

const text = 'Merhaba '.repeat(20)
const start: CampaignDraft = { run: 1, fields: { 'sms.text': text }, replayed: text.length }

test('new text is typed, replayed text is shown at once', async () => {
  const { result, rerender } = renderHook(useTypedDraft, { initialProps: start })
  expect(result.current?.['sms.text']).toBe(text)

  rerender({ ...start, fields: { 'sms.text': text, 'email.subject': text } })
  expect(result.current?.['email.subject'] ?? '').not.toBe(text)
  await waitFor(() => expect(result.current?.['email.subject']).toBe(text))
})

test('a new run starts from nothing', () => {
  const { result, rerender } = renderHook(useTypedDraft, { initialProps: start })
  rerender({ run: 2, fields: {}, replayed: 0 })
  expect(result.current).toEqual({})
})
