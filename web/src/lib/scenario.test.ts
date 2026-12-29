import { expect, test } from 'vitest'
import { Run, ScenarioMeta } from '@/api/scenario'
import { answers } from '@/test/scenario-examples'
import { conflict, type Fault, promised } from './scenario-faults'
import { evidence, promiseText } from './scenario-texts'
import { channelFlow, faultSpan, promiseTimer, runLength } from './scenario-timeline'

const conflicts = answers.conflicts as { faults: Fault[]; pairs: Record<string, [number, number][]> }
const examples = answers.promised as { faults: Fault[]; promises: { promise: string; fault?: string }[] }[]
const meta = ScenarioMeta.parse(answers.meta)
const sending = Run.parse(answers['run-sending'])
const ended = Run.parse(answers['run-ended'])

test('two faults clash here exactly when the runner refuses them', () => {
  const faults = conflicts.faults
  const found: Record<string, [number, number][]> = {}
  faults.forEach((a, i) => {
    faults.slice(0, i).forEach((b, j) => {
      const reason = conflict(meta, a, b)
      if (reason) (found[reason] ??= []).push([j, i])
    })
  })
  expect(found).toEqual(conflicts.pairs)
})

test('the promises shown before a run are those the runner judges', () => {
  for (const { faults, promises } of examples)
    expect(promised(meta, faults)).toEqual(
      promises.map(({ promise, fault }) => (fault ? { promise, fault } : { promise })),
    )
})

test('every promise has a text', () => {
  const names = [...meta.promises, ...meta.ai_promises, ...examples.flatMap((p) => p.promises.map((x) => x.promise))]
  expect(names.filter((name) => promiseText(name) === name)).toEqual([])
})

test('a channel stands still from the first refusal until it sends again', () => {
  expect(channelFlow(meta, sending, 'sms', 40)).toEqual([
    { from: 0, to: 5.4, isStopped: false },
    { from: 5.4, to: 40, isStopped: true },
  ])
  const flow = channelFlow(meta, ended, 'sms', 142.5)
  expect(flow.map(({ from, to, isStopped }) => [from, to, isStopped])).toEqual([
    [0, 5.4, false],
    [5.4, 101, true],
    [101, 128, false],
  ])
})

test('a block moves to where the fault really was', () => {
  const [outage, worker] = sending.faults
  expect(faultSpan(sending, outage!)).toEqual({ from: 5, to: 65, hasStarted: true })
  // Planned for the tenth second, met at the fourteenth.
  expect(faultSpan(sending, worker!)).toEqual({ from: 14, to: 74, hasStarted: true })
  expect(runLength(sending, 40)).toBe(120)
})

test('a promise about time counts from the end of the last fault', () => {
  const goesOn = { promise: 'goes_on', fault: 'worker' }
  expect(promiseTimer(sending, goesOn, 40)).toBeNull()
  expect(promiseTimer(sending, goesOn, 70)).toEqual({ spent: 5, isOver: false })
  expect(promiseTimer(ended, goesOn, 140)).toEqual({ spent: 32, isOver: true })
  expect(promiseTimer(ended, { promise: 'nobody_lost' }, 140)).toBeNull()
})

test('the evidence names numbers, limits and shortened waits', () => {
  const of = (promise: string) => evidence(ended.promises.find((p) => p.promise === promise)!)
  expect(of('nobody_lost')).toBe('7.999 kişi denetlendi, 1 tanesinde bozuldu.')
  expect(of('goes_on')).toBe("32 sn sürdü, sınır 2 dk 30 sn. Ölenlerden biri lider worker'dı.")
  expect(of('consent_respected')).toBe('İzinler 2 dakikadan uzun süre okunamadı.')
  expect(
    evidence({ promise: 'results_found', result: 'kept', checked: 9, broken: 0, undecided: 0, known: 0, planned_ms: 300_000, samples: [] }),
  ).toBe('9 istek denetlendi, hepsi uygun. Sistem 5 dk bekleyecekti, koşuda 20 saniyeye indirildi.')
})
