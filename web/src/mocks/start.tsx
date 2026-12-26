import { setupWorker } from 'msw/browser'
import { createRoot } from 'react-dom/client'
import * as z from 'zod'
import { ScenarioPicker } from './scenario-picker'
import { isScenarioName, type ScenarioName, scenarios } from './scenarios'
import { LoggedAction, playScenario } from './server'

const STORAGE_KEY = 'mock-server'
const Saved = z.object({
  name: z.string().refine(isScenarioName),
  startedAt: z.number(),
  log: z.array(LoggedAction),
})
type Saved = { name: ScenarioName; startedAt: number; log: LoggedAction[] }

function readSaved(): Saved | null {
  try {
    return Saved.parse(JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? 'null')) as Saved
  } catch {
    return null
  }
}

const save = (value: Saved) => sessionStorage.setItem(STORAGE_KEY, JSON.stringify(value))

/** ?senaryo= picks a scenario; the tab remembers it, because links inside the app drop it. */
function currentServer(): Saved {
  const saved = readSaved()
  const requested = new URLSearchParams(location.search).get('senaryo')
  if (saved && (requested === null || requested === saved.name)) return saved
  const name = isScenarioName(requested) ? requested : 'sorunsuz-yazim'
  const fresh = { name, startedAt: Date.now(), log: [] }
  save(fresh)
  return fresh
}

function play(name: ScenarioName) {
  sessionStorage.removeItem(STORAGE_KEY)
  const startsAtHome = name.endsWith('gecmis') || name === 'yanit-kayboldu'
  location.assign(`${startsAtHome ? '/' : '/campaigns/demo'}?senaryo=${name}`)
}

export async function startMocks() {
  const server = currentServer()
  const { handlers } = playScenario(scenarios[server.name], {
    startedAt: server.startedAt,
    log: server.log,
    onAction(action) {
      server.log.push(action)
      save(server)
    },
  })
  await setupWorker(...handlers).start({ quiet: true })
  const host = document.body.appendChild(document.createElement('div'))
  createRoot(host).render(<ScenarioPicker current={server.name} onPick={play} />)
}
