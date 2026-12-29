import type { ReactNode } from 'react'
import type { Fault, ScenarioMeta } from '@/api/scenario'
import { Button } from '@/components/ui/button'
import { NativeSelect } from '@/components/ui/native-select'
import { channelNames } from '@/lib/messages'
import { kindOf, momentNames, titleOf, withMoment } from '@/lib/scenario-faults'
import { formatSpan } from '@/lib/scenario-texts'

const starts = [0, 5, 10, 15, 20, 25, 30, 45, 60, 90, 120, 180, 240, 300]
/** A ready-made scenario may start a fault at another moment. */
const withOwn = (list: number[], own: number) => [...new Set([...list, own])].sort((a, b) => a - b)

type Props = {
  meta: ScenarioMeta
  fault: Fault
  clash: string | undefined
  onChange: (next: Fault) => void
  onRemove: () => void
}

export function FaultEditor({ meta, fault, clash, onChange, onRemove }: Props) {
  const kind = kindOf(meta, fault)
  const isWorker = fault.kind === 'worker_death'
  const channels = isWorker && !fault.moment ? [] : (kind?.channels ?? [])
  return (
    <section
      aria-label="Seçili arıza"
      className="flex flex-wrap items-end gap-x-4 gap-y-3 rounded-lg border-[1.5px] border-foreground px-3.5 py-3"
    >
      <h2 className="basis-full font-semibold">{titleOf(meta, fault)}</h2>
      {isWorker ? (
        <>
          <Field label="Ölen worker">
            <NativeSelect
              value={fault.count}
              onChange={(e) => onChange({ ...fault, count: Number(e.target.value) })}
            >
              {Array.from({ length: meta.workers }, (_, i) => i + 1).map((n) => (
                <option key={n}>{n}</option>
              ))}
            </NativeSelect>
          </Field>
          <Field label="Ölüm anı">
            <NativeSelect
              value={fault.moment ?? ''}
              onChange={(e) => onChange(withMoment(fault, e.target.value))}
            >
              <option value="">yalnızca saatine göre</option>
              {meta.moments.map((moment) => (
                <option key={moment} value={moment}>
                  {momentNames[moment] ?? moment}
                </option>
              ))}
            </NativeSelect>
          </Field>
        </>
      ) : null}
      {channels.length > 1 ? (
        <Field label="Kanal">
          <NativeSelect
            value={fault.channel}
            onChange={(e) => onChange({ ...fault, channel: e.target.value === 'sms' ? 'sms' : 'email' })}
          >
            {channels.map((channel) => (
              <option key={channel} value={channel}>
                {channelNames[channel]}
              </option>
            ))}
          </NativeSelect>
        </Field>
      ) : null}
      {kind?.is_of_ai ? null : (
        <Field label="Başlangıç">
          <NativeSelect
            value={fault.at}
            onChange={(e) => onChange({ ...fault, at: Number(e.target.value) })}
          >
            {withOwn(starts, fault.at).map((second) => (
              <option key={second} value={second}>
                {second === 0 ? 'hemen' : `${formatSpan(second * 1000)} sonra`}
              </option>
            ))}
          </NativeSelect>
        </Field>
      )}
      {fault.seconds ? (
        <Field label="Süre">
          <NativeSelect
            value={fault.seconds}
            onChange={(e) => onChange({ ...fault, seconds: Number(e.target.value) })}
          >
            {withOwn(kind?.durations ?? [], fault.seconds).map((second) => (
              <option key={second} value={second}>
                {formatSpan(second * 1000)}
              </option>
            ))}
          </NativeSelect>
        </Field>
      ) : null}
      <Button variant="outline" size="quiet" className="px-3 sm:ml-auto" onClick={onRemove}>
        Arızayı kaldır
      </Button>
      {clash ? (
        <p role="alert" className="basis-full text-sm font-medium text-destructive">
          {clash}
        </p>
      ) : null}
    </section>
  )
}

const Field = ({ label, children }: { label: string; children: ReactNode }) => (
  <label className="grid gap-1 text-sm">
    {label}
    {children}
  </label>
)
