import { PlusIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import type { Fault, FaultKind, ScenarioMeta } from '@/api/scenario'
import { Alert, AlertTitle } from '@/components/ui/alert'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { NativeSelect } from '@/components/ui/native-select'
import {
  blockTitle,
  clashes,
  isSendingLane,
  kindOf,
  kindsOfLane,
  type Lane,
  lanes,
  lanesOf,
  newFault,
  OWN_SCENARIO,
  presetName,
  promised,
  titleOf,
} from '@/lib/scenario-faults'
import { explain } from '@/lib/scenario-proof'
import { formatSpan, promiseText, startError } from '@/lib/scenario-texts'
import { setupLength } from '@/lib/scenario-timeline'
import { cn } from '@/lib/utils'
import { FaultEditor } from './fault-editor'
import { useHeadingFocus } from './heading-focus'
import { BlockerNotice, DockerNotice } from './notices'
import { ResultMark } from './result-mark'
import { FaultButton, Timeline, TimelineRow } from './timeline'
import type { Wish } from './use-start-run'

export type Draft = { preset: string; faults: Fault[] }

/** Something worth running at once, so the first look already explains the line. */
export function firstDraft({ presets, is_docker_available }: ScenarioMeta): Draft {
  const id = is_docker_available ? 'case_together' : 'approved_twice'
  const preset = presets.find((p) => p.id === id) ?? presets[0]
  return { preset: preset?.id ?? '', faults: preset?.faults ?? [] }
}

type Props = {
  meta: ScenarioMeta
  draft: Draft
  onDraft: (next: Draft) => void
  start: { isPending: boolean; error: Error | null; mutate: (wish: Wish) => void }
}

export function Setup({ meta, draft: { preset, faults }, onDraft, start }: Props) {
  const heading = useHeadingFocus()
  const line = useRef<HTMLElement>(null)
  const [chosenID, setChosenID] = useState<string | null>(null)
  const chosen = faults.find((f) => f.id === chosenID)
  const clash = clashes(meta, faults)
  const isOfAI = faults.some((f) => kindOf(meta, f)?.is_of_ai)
  const needsDocker = (list: Fault[]) =>
    !meta.is_docker_available && list.some((f) => kindOf(meta, f)?.is_death)
  const measured = meta.presets.find((p) => p.id === preset)?.seconds

  const own = (next: Fault[]) => onDraft({ preset: '', faults: next })
  function pick(id: string) {
    setChosenID(null)
    onDraft({ preset: id, faults: meta.presets.find((p) => p.id === id)?.faults ?? [] })
  }
  function add(kind: FaultKind, lane: Lane) {
    const fault = newFault(kind, lane, faults)
    own([...faults, fault])
    setChosenID(fault.id)
  }
  function remove(fault: Fault) {
    own(faults.filter((f) => f !== fault))
    line.current?.focus({ preventScroll: true })
  }

  const hint = needsDocker(faults)
    ? "Seçtiğin arıza Docker'a erişim ister. Kaldır veya yukarıdaki komutu çalıştır."
    : faults.length === 0
      ? 'Bir satırdaki artıya basıp arıza ekle veya hazır senaryo seç.'
      : 'Ayarını değiştirmek için bir arızaya bas.'
  const firstClash = clash.values().next().value

  return (
    <>
      <title>Senaryo modu</title>
      <div className="flex flex-wrap items-end gap-x-6 gap-y-3">
        <div>
          <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold outline-none">
            Senaryo modu
          </h1>
          <p className="max-w-prose text-muted-foreground">
            Arızaları zaman çizgisine koy, gerçek sistemde çalıştır, sözlerin tutulup tutulmadığını gör.
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-3 sm:ml-auto">
          <label className="grid gap-1 text-sm">
            Hazır senaryo
            <NativeSelect className="min-h-11 text-base" value={preset} onChange={(e) => pick(e.target.value)}>
              <option value="">{faults.length > 0 && !preset ? OWN_SCENARIO : 'Boş senaryo'}</option>
              {meta.presets.map(({ id, faults: list }) => (
                <option key={id} value={id} disabled={needsDocker(list)}>
                  {presetName(id)}
                </option>
              ))}
            </NativeSelect>
          </label>
          <Button
            aria-describedby="scenario-hint"
            disabled={
              start.isPending || !!meta.blocker || faults.length === 0 || clash.size > 0 || needsDocker(faults)
            }
            onClick={() => start.mutate(preset ? { preset } : { faults })}
          >
            {start.isPending ? 'Başlatılıyor…' : 'Koşuyu başlat'}
          </Button>
        </div>
      </div>

      {start.error ? (
        <Alert variant="destructive">
          <AlertTitle>{startError(start.error)}</AlertTitle>
        </Alert>
      ) : null}
      {meta.blocker ? <BlockerNotice blocker={meta.blocker} /> : null}
      {meta.is_docker_available ? null : <DockerNotice />}

      <div className="grid gap-3">
        <Timeline ref={line} length={setupLength(faults)}>
          {lanes.map((lane) => {
            const isClosed = isOfAI && isSendingLane(lane.id)
            const own = faults.filter((f) => {
              const kind = kindOf(meta, f)
              return kind && lanesOf(kind, f.channel).includes(lane.id)
            })
            return (
              <TimelineRow
                key={lane.id}
                name={lane.name}
                aside={
                  <AddFault
                    lane={lane}
                    kinds={kindsOfLane(meta, lane.id)}
                    isClosed={isClosed}
                    isDockerAvailable={meta.is_docker_available}
                    onAdd={(kind) => add(kind, lane.id)}
                  />
                }
              >
                {own.map((fault) => (
                  <FaultButton
                    key={fault.id}
                    title={blockTitle(meta, fault, lane.id)}
                    from={fault.at}
                    to={fault.at + (fault.seconds ?? 0)}
                    hasClash={clash.has(fault.id)}
                    aria-pressed={fault === chosen}
                    onClick={() => setChosenID(fault === chosen ? null : fault.id)}
                  />
                ))}
                {isClosed ? (
                  <p className="text-sm text-muted-foreground">AI koşusunda mesaj gönderilmez, bu satır kapalı.</p>
                ) : null}
              </TimelineRow>
            )
          })}
        </Timeline>
        {chosen ? (
          <FaultEditor
            meta={meta}
            fault={chosen}
            clash={clash.get(chosen.id)}
            onChange={(next) => own(faults.map((f) => (f === chosen ? next : f)))}
            onRemove={() => remove(chosen)}
          />
        ) : null}
        <p
          id="scenario-hint"
          role={firstClash ? 'alert' : undefined}
          className={cn('text-sm text-muted-foreground', firstClash && 'font-medium text-destructive', firstClash && chosen && clash.has(chosen.id) && 'sr-only')}
        >
          {firstClash ?? hint}
        </p>
      </div>

      <Promised meta={meta} faults={faults} />
      <p className="max-w-prose text-sm text-muted-foreground">
        {isOfAI
          ? 'Mesaj gönderilmez; kampanya hazır olunca koşu biter.'
          : '3.000 SMS ve 5.000 email yalnızca deneme servisine gönderilir.'}{' '}
        AI için para harcanmaz. {measured ? `Koşu yaklaşık ${formatSpan(measured * 1000)} sürer. ` : null}
        Koşu sürerken gönderilen başka kampanyalar da arızalardan etkilenir.
      </p>
    </>
  )
}

type AddFaultProps = {
  lane: { id: Lane; name: string }
  kinds: FaultKind[]
  isClosed: boolean
  isDockerAvailable: boolean
  onAdd: (kind: FaultKind) => void
}
function AddFault({ lane, kinds, isClosed, isDockerAvailable, onAdd }: AddFaultProps) {
  const isOff = (kind: FaultKind) => kind.is_death && !isDockerAvailable
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={`${lane.name}: arıza ekle`}
        disabled={isClosed || kinds.every(isOff)}
        className={cn(
          buttonVariants({ variant: 'outline', size: 'icon' }),
          'cursor-pointer border-input pointer-coarse:size-11',
        )}
      >
        <PlusIcon aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        {kinds.map((kind) => (
          <DropdownMenuItem key={kind.kind} disabled={isOff(kind)} onClick={() => onAdd(kind)}>
            {kind.title}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** Several faults may promise the same, so each promise stands here once, with their names. */
function Promised({ meta, faults }: { meta: ScenarioMeta; faults: Fault[] }) {
  const titles = new Map<string, Set<string>>()
  for (const { promise, fault: id } of promised(meta, faults)) {
    const fault = faults.find((f) => f.id === id)
    const names = titles.get(promise) ?? new Set()
    if (fault) names.add(titleOf(meta, fault))
    titles.set(promise, names)
  }
  const ofFaultsFirst = [...titles].sort(([, a], [, b]) => Number(b.size > 0) - Number(a.size > 0))
  return (
    <section aria-labelledby="promised">
      <h2 id="promised" className="text-lg font-semibold">
        Denetlenecek sözler
      </h2>
      <ul className="mt-1 grid gap-x-8 md:grid-cols-2">
        {ofFaultsFirst.map(([promise, names]) => (
          <li key={promise} className="grid grid-cols-[1.25rem_1fr] gap-x-2.5 border-t py-2">
            <ResultMark result="open" className="mt-0.5" />
            <div>
              <p className="font-medium">{promiseText(promise)}</p>
              <p className="text-sm text-muted-foreground">{explain(promise)}</p>
              {names.size > 0 ? <p className="text-sm text-muted-foreground">Arıza: {[...names].join(', ')}</p> : null}
            </div>
          </li>
        ))}
      </ul>
    </section>
  )
}
