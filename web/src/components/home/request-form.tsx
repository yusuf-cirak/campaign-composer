import { useMutation } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { createCampaign } from '@/api/actions'
import { ApiError } from '@/api/client'
import type { Meta } from '@/api/schema'
import { Button } from '@/components/ui/button'
import { useIntentKey } from '@/lib/intent-key'
import { answerLost, requestError } from '@/lib/messages'

const hasCode = (error: Error | null, code: string) =>
  error instanceof ApiError && error.code === code

type Props = { examples: Meta['example_prompts']; initialPrompt: string }

export function RequestForm({ examples, initialPrompt }: Props) {
  const navigate = useNavigate()
  const [prompt, setPrompt] = useState(initialPrompt)
  const textarea = useRef<HTMLTextAreaElement>(null)
  const sending = useRef(false)
  const { keyFor, finish } = useIntentKey()

  const create = useMutation({
    async mutationFn(text: string) {
      // The key becomes the campaign's id (spec §5).
      const key = keyFor(text)
      try {
        await createCampaign(text, key)
      } catch (error) {
        // An earlier try with this key did reach the server: the campaign exists.
        if (!(error instanceof Error) || !hasCode(error, 'generation_in_progress')) {
          if (error instanceof Error && !answerLost(error)) finish()
          throw error
        }
      }
      return key
    },
    onSuccess: (id) => navigate({ to: '/campaigns/$id', params: { id } }),
    onError: () => textarea.current?.focus(),
    onSettled() {
      sending.current = false
    },
  })

  function submit() {
    // A second click can arrive before the disabled button is on screen.
    if (sending.current || !prompt.trim()) return
    sending.current = true
    create.mutate(prompt.trim())
  }

  function fill(text: string) {
    setPrompt(text)
    create.reset()
    textarea.current?.focus()
  }

  return (
    <form
      aria-label="Yeni kampanya"
      className="rounded-2xl bg-card px-5 py-4.5"
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
    >
      <h1 className="mb-3 text-2xl leading-tight font-semibold text-balance">
        <label htmlFor="prompt">Kime, ne göndermek istiyorsun?</label>
      </h1>
      <textarea
        id="prompt"
        ref={textarea}
        value={prompt}
        readOnly={create.isPending}
        onChange={(event) => setPrompt(event.target.value)}
        placeholder="Müşterileri, teklifi, son gününü ve kanalı yaz."
        aria-invalid={create.isError}
        aria-describedby={create.isError ? 'prompt-error' : undefined}
        className="field-sizing-content block max-h-80 min-h-28 w-full resize-none rounded-lg border border-input bg-background px-3 py-2.5 text-lg placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-invalid:border-2 aria-invalid:border-destructive"
      />
      {create.error ? (
        <p id="prompt-error" role="alert" className="mt-2 text-sm text-destructive">
          {hasCode(create.error, 'test_mode_example_only')
            ? 'Test modunda yalnızca örnek istekler çalışır. Yazdığın metin duruyor; aşağıdaki örneklerden birini seçebilirsin.'
            : requestError(create.error)}
        </p>
      ) : null}
      <div className="mt-3 flex flex-col gap-3 md:flex-row md:items-end md:justify-between md:gap-6">
        <div>
          <p className="text-sm text-muted-foreground">Örnekler kutuyu doldurur:</p>
          <div className="flex flex-wrap gap-x-5">
            {examples.map(({ title, text }) => (
              <button
                key={title}
                type="button"
                disabled={create.isPending}
                onClick={() => fill(text)}
                className="min-h-9 cursor-pointer text-start text-sm underline decoration-input underline-offset-4 hover:decoration-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:text-muted-foreground pointer-coarse:min-h-11"
              >
                {title}
              </button>
            ))}
          </div>
        </div>
        <Button type="submit" disabled={create.isPending || !prompt.trim()}>
          {create.isPending ? 'Gönderiliyor' : 'Kampanyayı hazırla'}
        </Button>
      </div>
    </form>
  )
}
