import { useRef } from 'react'
import { answerLost } from './messages'

export function uuidv7(now = Date.now()): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  new DataView(bytes.buffer).setUint16(0, Math.floor(now / 2 ** 32))
  new DataView(bytes.buffer).setUint32(2, now % 2 ** 32)
  bytes[6] = ((bytes[6] ?? 0) & 0x0f) | 0x70
  bytes[8] = ((bytes[8] ?? 0) & 0x3f) | 0x80
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}

/**
 * Runs a request with one Idempotency-Key per intent (spec §5). Repeating the same intent after a
 * lost answer keeps the key, so the server cannot run it twice. Any real answer ends the intent.
 */
export function useIntentKey() {
  const current = useRef<{ intent: string; key: string } | null>(null)
  return async <T,>(intent: string, send: (key: string) => Promise<T>): Promise<T> => {
    if (current.current?.intent !== intent) current.current = { intent, key: uuidv7() }
    const { key } = current.current
    try {
      const answer = await send(key)
      current.current = null
      return answer
    } catch (error) {
      if (error instanceof Error && !answerLost(error)) current.current = null
      throw error
    }
  }
}
