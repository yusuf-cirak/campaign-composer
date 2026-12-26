import type { Campaign } from '@/api/schema'
import { emailContent, smsContent } from './fixtures'

/** One thing the pretend server does. `wait` counts from the previous step. */
export type Step = { wait?: number } & (
  | { do: 'state'; state: Campaign }
  | { do: 'draft'; run: number; field: string; delta: string }
  | { do: 'reset'; run: number }
  /** drop: streams close once. refuse: streams close, new ones get 502. mute: nothing is sent. */
  | { do: 'drop' | 'refuse' | 'mute' | 'recover' }
)

export const state = (state: Campaign, wait = 0): Step => ({ do: 'state', state, wait })

export function write(run: number, field: string, text: string): Step[] {
  const chunks = text.match(/.{1,14}/gsu) ?? []
  return chunks.map((delta) => ({ do: 'draft', run, field, delta, wait: 90 }))
}

export const writeSms = (run: number) => write(run, 'sms.text', smsContent.text)
export const writeEmail = (run: number, email = emailContent) => [
  ...write(run, 'email.subject', email.subject),
  ...write(run, 'email.heading', email.heading),
  ...email.paragraphs.flatMap((p, i) => write(run, `email.paragraphs.${i}`, p)),
  ...write(run, 'email.button_text', email.button_text),
]
