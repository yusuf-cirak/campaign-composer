import { useEffect, useRef, useState } from 'react'
import { type CampaignDraft, draftLength } from './use-campaign-live'

const TICK_MS = 40

function take(fields: Record<string, string>, count: number): Record<string, string> {
  const shown: Record<string, string> = {}
  let left = count
  for (const [field, text] of Object.entries(fields)) {
    if (left <= 0) break
    const characters = [...text]
    shown[field] = characters.slice(0, left).join('')
    left -= characters.length
  }
  return shown
}

/**
 * Lets arrived text appear a few letters at a time (D50). It never shows text that has not
 * arrived, speeds up when it falls behind, and shows replayed text at once.
 */
export function useTypedDraft(draft: CampaignDraft | null): Record<string, string> | null {
  const [typed, setTyped] = useState({ run: 0, count: 0 })
  const total = draft ? draftLength(draft.fields) : 0
  const count = Math.max(typed.run === draft?.run ? typed.count : 0, draft?.replayed ?? 0)
  const behind = count < total

  const latest = useRef({ run: 0, count, total })
  useEffect(() => {
    latest.current = { run: draft?.run ?? 0, count, total }
  })

  useEffect(() => {
    if (!behind) return
    const instant = matchMedia('(prefers-reduced-motion: reduce)').matches
    const timer = setInterval(() => {
      const { run, count, total } = latest.current
      const step = instant ? total : Math.max(3, Math.ceil((total - count) / 8))
      setTyped({ run, count: Math.min(total, count + step) })
    }, TICK_MS)
    return () => clearInterval(timer)
  }, [behind])

  return draft && take(draft.fields, count)
}
