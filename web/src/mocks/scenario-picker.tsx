import { type Scenario, type ScenarioName, isScenarioName, scenarios } from './scenarios'

const groups = ['Hazırlık', 'Takip', 'Ortak'] as const
const entries = Object.entries<Scenario>(scenarios)

type Props = { current: ScenarioName; onPick: (name: ScenarioName) => void }

export function ScenarioPicker({ current, onPick }: Props) {
  return (
    <details className="fixed top-2 left-1/2 z-10 -translate-x-1/2 rounded-md border border-black bg-[#ffe45c] px-3 py-1.5 text-sm text-black">
      <summary className="cursor-pointer">Senaryo</summary>
      <label className="my-2 block">
        <span className="sr-only">Senaryo seç</span>
        <select
          className="max-w-56 border border-black bg-white p-1"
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
    </details>
  )
}
