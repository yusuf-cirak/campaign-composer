import { useQuery } from '@tanstack/react-query'
import { MessageSquarePlusIcon } from 'lucide-react'
import { useId, useRef } from 'react'
import { revise, sendChange } from '@/api/actions'
import { hasCode } from '@/api/client'
import { metaQuery } from '@/api/queries'
import type { Campaign } from '@/api/schema'
import { textFits, TextMeter } from '@/components/text-meter'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { useIntentKey } from '@/lib/intent-key'
import { busyWith, findChannel, type Part, textOf } from '@/lib/preparation'
import { ActionError, focusCard } from './card'
import { usePreparation } from './preparation-context'
import { useCampaignAction } from './use-campaign-action'

const LIMIT = 500

export function InstructionToggle({ part }: { part: Part }) {
  const { instructions, setInstruction } = usePreparation()
  const { open } = instructions[part]
  return (
    <Button
      variant="ghost"
      size="quiet"
      aria-expanded={open}
      onClick={() => setInstruction(part, { open: !open })}
    >
      <MessageSquarePlusIcon data-icon="inline-start" />
      Düzenleme iste
    </Button>
  )
}

const questions: Record<Part, string> = {
  audience: 'Kitlede ne değişsin?',
  sms: "SMS'te ne değişsin?",
  email: "Email'de ne değişsin?",
}

export function InstructionBox({ part }: { part: Part }) {
  const { campaign, instructions, setInstruction } = usePreparation()
  const { data: meta } = useQuery(metaQuery)
  const { open, text } = instructions[part]
  const box = useRef<HTMLTextAreaElement>(null)
  const id = useId()
  const withKey = useIntentKey()
  const revised = (c: Campaign) =>
    part === 'audience' ? c.audience?.description : textOf(findChannel(c, part))
  const send = useCampaignAction<string>(
    campaign.id,
    (instruction) =>
      withKey(`${part}:${instruction}`, (key) =>
        sendChange(campaign, revised, (c) => revise(c, part, instruction, key)),
      ),
    () => {
      focusCard(box.current)
      setInstruction(part, { open: false, text: '' })
    },
  )
  if (!open) return null

  const busy = busyWith(campaign)
  const sendable = textFits(text, LIMIT)
  const invalid =
    hasCode(send.error, 'test_mode_example_only') || (!!text.trim() && !sendable)
  return (
    <form
      className="grid gap-1.5"
      onSubmit={(event) => {
        event.preventDefault()
        if (sendable && !busy) send.run(text.trim())
      }}
    >
      <div className="flex items-end gap-2">
        <Textarea
          ref={box}
          autoFocus
          rows={1}
          name="instruction"
          autoComplete="off"
          value={text}
          readOnly={send.isPending}
          placeholder="Ne değişsin?"
          aria-label={questions[part]}
          aria-invalid={invalid}
          aria-describedby={`${id}-error ${id}-busy ${id}-length`}
          className="max-h-24 min-h-11 resize-none"
          onChange={(event) => setInstruction(part, { text: event.target.value })}
        />
        <Button type="submit" disabled={!!busy || send.isPending || !sendable}>
          {send.isPending ? 'Gönderiliyor…' : 'Gönder'}
        </Button>
      </div>
      <ActionError id={`${id}-error`} error={send.error} />
      {busy ? (
        <p id={`${id}-busy`} className="text-sm text-muted-foreground">
          {busy}, bitince gönderebilirsin.
        </p>
      ) : null}
      <div className="flex flex-wrap gap-x-4">
        {meta?.example_instructions[part].map((example) => (
          <button
            key={example}
            type="button"
            disabled={send.isPending}
            onClick={() => {
              setInstruction(part, { text: example })
              send.reset()
              box.current?.focus()
            }}
            className="min-h-9 cursor-pointer text-start text-sm underline decoration-input underline-offset-4 hover:decoration-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:text-muted-foreground pointer-coarse:min-h-11"
          >
            {example}
          </button>
        ))}
        <TextMeter
          id={`${id}-length`}
          text={text}
          limit={LIMIT}
          className="ml-auto self-center"
        />
      </div>
    </form>
  )
}
