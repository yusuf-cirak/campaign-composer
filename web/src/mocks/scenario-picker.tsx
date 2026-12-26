import { type Scenario, type ScenarioName, isScenarioName, scenarios } from './scenarios'

const groups = ['Hazırlık', 'Takip', 'Ortak'] as const
const entries = Object.entries<Scenario>(scenarios)

type Props = { current: ScenarioName; onPick: (name: ScenarioName) => void }

export function ScenarioPicker({ current, onPick }: Props) {
  return (
    <div className="fixed bottom-2 left-2 flex items-center gap-2 rounded-lg border bg-background p-2 text-xs shadow-sm">
      <label className="flex items-center gap-2">
        Senaryo
        <select
          className="rounded-md border border-input bg-background p-1"
          value={current}
          onChange={(event) => {
            if (isScenarioName(event.target.value)) onPick(event.target.value)
          }}
        >
          {groups.map((group) => (
            <optgroup key={group} label={group}>
              {entries
                .filter(([, scenario]) => scenario.group === group)
                .map(([name, scenario]) => (
                  <option key={name} value={name}>
                    {scenario.label}
                  </option>
                ))}
            </optgroup>
          ))}
        </select>
      </label>
      <button type="button" className="underline" onClick={() => onPick(current)}>
        Baştan oynat
      </button>
    </div>
  )
}
