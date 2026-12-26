import { setupWorker } from 'msw/browser'
import { createRoot } from 'react-dom/client'
import { ScenarioPicker } from './scenario-picker'
import { isScenarioName, type ScenarioName, scenarios } from './scenarios'
import { playScenario } from './server'

const STORAGE_KEY = 'mock-scenario'

/** Reads ?senaryo=, then remembers it for the tab because links inside the app drop it. */
function currentScenario(): { name: ScenarioName; startedAt: number } {
  const [savedName = null, savedStart] = sessionStorage.getItem(STORAGE_KEY)?.split('|') ?? []
  const requested = new URLSearchParams(location.search).get('senaryo')
  const wanted = requested ?? savedName
  const name = isScenarioName(wanted) ? wanted : 'sorunsuz-yazim'
  if (name === savedName) return { name, startedAt: Number(savedStart) }
  const startedAt = Date.now()
  sessionStorage.setItem(STORAGE_KEY, `${name}|${startedAt}`)
  return { name, startedAt }
}

function play(name: ScenarioName) {
  sessionStorage.removeItem(STORAGE_KEY)
  const page = scenarios[name].group === 'Ortak' && name.endsWith('gecmis') ? '/' : '/campaigns/demo'
  location.assign(`${page}?senaryo=${name}`)
}

export async function startMocks() {
  const { name, startedAt } = currentScenario()
  await setupWorker(...playScenario(scenarios[name], startedAt).handlers).start({ quiet: true })
  const host = document.body.appendChild(document.createElement('div'))
  createRoot(host).render(<ScenarioPicker current={name} onPick={play} />)
}
