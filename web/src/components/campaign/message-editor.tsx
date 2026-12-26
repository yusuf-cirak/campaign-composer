import { useId, useRef } from 'react'
import { saveContent, sendChange } from '@/api/actions'
import { hasCode } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import {
  busyWith,
  type Channel,
  findChannel,
  type MessageText,
  sameText,
  textOf,
  toContent,
} from '@/lib/preparation'
import { ActionError, focusCard } from './card'
import { FinalText, SmsMeter, SubjectMeter } from './message-text'
import { Notice } from './notice'
import { type Edit, usePreparation } from './preparation-context'
import { useCampaignAction } from './use-campaign-action'

const emailFields = [
  ['subject', 'Konu'],
  ['heading', 'Başlık'],
  ['body', 'Metin'],
  ['button_text', 'Düğme yazısı'],
] as const

export function MessageEditor({ channel, edit }: { channel: Channel; edit: Edit }) {
  const { campaign, setEdit } = usePreparation()
  const name = channel.channel
  const form = useRef<HTMLFormElement>(null)
  const id = useId()
  const onScreen = textOf(channel)

  function close() {
    focusCard(form.current)
    setEdit(name, null)
  }
  const save = useCampaignAction<MessageText>(
    campaign.id,
    (mine) =>
      sendChange(
        campaign,
        (c) => textOf(findChannel(c, name)),
        (c) => saveContent(c, name, toContent(mine)),
      ),
    close,
  )

  const { seen, mine } = edit
  const conflict = !save.isPending && !sameText(onScreen, seen) && !sameText(onScreen, mine)
  const busy = busyWith(campaign)
  const empty = Object.values(mine).some((text) => !text.trim())
  const write = (field: string, text: string) =>
    setEdit(name, { seen, mine: { ...mine, [field]: text } })
  const field = (key: string) => ({
    id: `${id}-${key}`,
    name: key,
    autoComplete: 'off',
    value: mine[key] ?? '',
    readOnly: save.isPending,
    onChange: (event: { target: { value: string } }) => write(key, event.target.value),
  })

  return (
    <form
      ref={form}
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault()
        if (busy || empty) return
        if (sameText(mine, onScreen)) close()
        else save.run(mine)
      }}
    >
      {conflict ? (
        <div role="alert">
          <Notice tone="warning" title="Bu metin sen yazarken değişti">
            <p>Yeni hali aşağıda. Yazdığın metin de duruyor; birini seç.</p>
            <div className="w-full">
              <FinalText channel={channel} />
            </div>
            <Button type="button" variant="outline" onClick={close}>
              Yenisini al
            </Button>
          </Notice>
        </div>
      ) : null}
      {name === 'sms' ? (
        <>
          <label htmlFor={`${id}-text`} className="text-sm font-medium">
            SMS metni
          </label>
          <Textarea {...field('text')} autoFocus aria-describedby={`${id}-size`} />
          <p className="text-sm text-muted-foreground">
            Sonuna eklenir: {channel.content?.opt_out_text}
          </p>
          <SmsMeter
            id={`${id}-size`}
            text={mine.text ?? ''}
            optOut={channel.content?.opt_out_text ?? ''}
          />
        </>
      ) : (
        <>
          {emailFields.map(([key, label]) => (
            <div key={key} className="grid gap-1 sm:grid-cols-[6.5rem_minmax(0,1fr)] sm:items-center">
              <label htmlFor={`${id}-${key}`} className="text-sm font-medium">
                {label}
              </label>
              {key === 'body' ? (
                <Textarea {...field(key)} className="max-h-60" />
              ) : (
                <Input
                  {...field(key)}
                  autoFocus={key === 'subject'}
                  aria-describedby={key === 'subject' ? `${id}-size` : undefined}
                />
              )}
            </div>
          ))}
          <SubjectMeter id={`${id}-size`} subject={mine.subject ?? ''} />
        </>
      )}
      {conflict && hasCode(save.error, 'stale_version') ? null : <ActionError error={save.error} />}
      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" disabled={!!busy || empty || save.isPending}>
          {save.isPending ? 'Kaydediliyor…' : conflict ? 'Benimkini kaydet' : 'Kaydet'}
        </Button>
        {conflict ? null : (
          <Button type="button" variant="outline" disabled={save.isPending} onClick={close}>
            Vazgeç
          </Button>
        )}
        {busy || empty ? (
          <p className="text-sm text-muted-foreground">
            {busy ? `${busy}, bitince kaydedebilirsin.` : 'Boş alan bırakma.'}
          </p>
        ) : null}
      </div>
    </form>
  )
}
