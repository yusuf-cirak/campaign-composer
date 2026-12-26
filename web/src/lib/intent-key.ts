import { useRef } from 'react'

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
 * One Idempotency-Key per intent (spec §5). Repeating the same intent after a lost answer keeps
 * the key, so the server cannot run it twice. Call `finish` once the server has answered.
 */
export function useIntentKey() {
  const current = useRef<{ intent: string; key: string } | null>(null)
  return {
    keyFor(intent: string) {
      if (current.current?.intent !== intent) current.current = { intent, key: uuidv7() }
      return current.current.key
    },
    finish() {
      current.current = null
    },
  }
}
