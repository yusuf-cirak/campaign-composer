import { createContext, use } from 'react'
import type { Campaign } from '@/api/schema'
import type { ChannelName, MessageText, Part } from '@/lib/preparation'

export type Instruction = { open: boolean; text: string }
/** `seen` is the text the marketer started from; it shows whether someone else changed it since. */
export type Edit = { seen: MessageText; mine: MessageText }

type Preparation = {
  campaign: Campaign
  /** Text the AI has written so far, per field. */
  typed: Record<string, string> | null
  /** The channel the AI is on. */
  writing: ChannelName | null
  instructions: Record<Part, Instruction>
  setInstruction: (part: Part, change: Partial<Instruction>) => void
  edits: Partial<Record<ChannelName, Edit>>
  setEdit: (channel: ChannelName, edit: Edit | null) => void
  showLive: () => void
}

/** Unsaved text lives above the steps, so moving between them never loses it. */
export const PreparationContext = createContext<Preparation | null>(null)

export function usePreparation(): Preparation {
  const value = use(PreparationContext)
  if (!value) throw new Error('usePreparation needs a PreparationContext')
  return value
}
