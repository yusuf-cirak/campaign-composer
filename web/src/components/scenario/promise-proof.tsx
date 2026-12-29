import { useState } from 'react'
import type { Run, ScenarioMeta } from '@/api/scenario'
import { channelNames, formatNumber } from '@/lib/messages'
import { type Group, groupText, type Item, itemText, stepText } from '@/lib/scenario-proof'
import { clock } from '@/lib/scenario-texts'
import { clockOf } from '@/lib/scenario-timeline'
import { cn } from '@/lib/utils'
import { ResultMark } from './result-mark'

type Props = { meta: ScenarioMeta; run: Run }

/** Where everybody ended who was looked at. A bad group stays in the list when it is empty: that is the proof. */
export function Proof({ groups, ...props }: Props & { groups: Group[] }) {
  if (groups.length === 0) return null
  return (
    <ul className="mt-1.5 text-sm">
      {groups.toSorted((a, b) => Number(a.count === 0) - Number(b.count === 0)).map((group) => (
        <li key={group.name}>
          {group.items.length > 0 ? <OpenGroup group={group} {...props} /> : <GroupLine group={group} />}
        </li>
      ))}
    </ul>
  )
}

function GroupLine({ group: { name, result, count } }: { group: Group }) {
  const isBad = result === 'broken' && count > 0
  return (
    <span
      className={cn(
        'grid grid-cols-[1rem_3.25rem_1fr] items-baseline gap-x-2 py-1',
        count === 0 && 'text-muted-foreground',
        isBad && 'font-semibold text-failed',
      )}
    >
      {count > 0 && (result === 'kept' || result === 'broken' || result === 'known_limit') ? (
        <ResultMark result={result} className="size-4 self-center" />
      ) : (
        <span />
      )}
      <span className="text-right font-semibold tabular-nums">{formatNumber(count)}</span>
      <span>{groupText(name)}</span>
    </span>
  )
}

function OpenGroup({ group, meta, run }: Props & { group: Group }) {
  // Lists are long and there are many of them, so a closed one is not drawn.
  const [isOpen, setIsOpen] = useState(false)
  const { name, count, items } = group
  return (
    <details onToggle={(e) => setIsOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer rounded-xs underline-offset-4 [list-style:none] hover:underline pointer-coarse:py-2 [&::-webkit-details-marker]:hidden">
        <span className="grid grid-cols-[1fr_auto] items-baseline gap-2">
          <GroupLine group={group} />
          <span className="text-muted-foreground underline">{isOpen ? 'Gizle' : 'Listele'}</span>
        </span>
      </summary>
      {isOpen ? (
        <div className="mb-3 max-h-96 overflow-y-auto rounded-sm border bg-muted/40 px-3" tabIndex={0} role="region" aria-label={`${formatNumber(count)} ${groupText(name)}`}>
          {items.length < count ? (
            <p className="py-2 text-muted-foreground">
              {formatNumber(count)} kayıttan ilk {items.length} tanesi. Sayının tamamı denetlendi.
            </p>
          ) : null}
          <ol className="divide-y">
            {items.map((item, i) => (
              <li key={item.delivery ?? item.batch ?? i} className="py-2">
                <ItemLine group={name} item={item} meta={meta} run={run} />
              </li>
            ))}
          </ol>
        </div>
      ) : null}
    </details>
  )
}

function ItemLine({ group, item, meta, run }: Props & { group: string; item: Item }) {
  const at = clockOf(run)
  const { delivery, batch, steps = [] } = item
  return (
    <>
      <p className="flex flex-wrap gap-x-3">
        <span className="font-medium">{itemText(group, item)}</span>
        {delivery || batch ? (
          <code className="text-xs leading-5 wrap-anywhere text-muted-foreground">
            {delivery ? 'gönderim' : 'istek'} {delivery ?? batch}
          </code>
        ) : null}
      </p>
      {steps.length > 0 ? (
        <ol>
          {steps.map((step, i) => (
            <li key={i} className="grid grid-cols-[2.75rem_1fr] gap-2">
              <span className="text-muted-foreground tabular-nums">{clock(at(step.at))}</span>
              <span>{stepText(step, meta)}</span>
            </li>
          ))}
        </ol>
      ) : null}
    </>
  )
}

const copies = ['0', '1', '2', '3', '4 ve üstü']

/** How many people got how many messages: the first question of anybody who looks at a run. */
export function Received({ run: { received } }: { run: Run }) {
  if (received.length === 0) return null
  return (
    <section aria-labelledby="received">
      <h2 id="received" className="text-lg font-semibold">
        Kaç kişi kaç mesaj aldı
      </h2>
      <p className="max-w-prose text-sm text-muted-foreground">
        Provider'ın teslim ettiği mesajlar kişi kişi sayıldı. SMS ve email ayrı satırdadır; ikisini de alan kişi iki satırda da
        1 mesaj sayılır.
      </p>
      <div className="mt-2 overflow-x-auto" tabIndex={0} role="region" aria-labelledby="received">
        <table className="w-full max-w-2xl text-right tabular-nums">
          <thead>
            <tr className="border-b text-sm text-muted-foreground">
              <th scope="col" className="py-1.5 pr-3 text-left font-normal">
                Aldığı mesaj
              </th>
              {copies.map((n) => (
                <th key={n} scope="col" className="px-2 py-1.5 font-normal whitespace-nowrap">
                  {n}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {received.map(({ channel, people }) => (
              <tr key={channel} className="border-b">
                <th scope="row" className="py-1.5 pr-3 text-left font-medium">
                  {channelNames[channel]}
                </th>
                {people.map((n, i) => (
                  <td key={copies[i]} className={cn('px-2 py-1.5 whitespace-nowrap', n === 0 ? 'text-muted-foreground' : 'font-semibold')}>
                    {formatNumber(n)} <span className="text-sm font-normal text-muted-foreground max-sm:sr-only">kişi</span>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}
