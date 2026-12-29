import { expect, test } from 'vitest'
import { Run, ScenarioMeta } from '@/api/scenario'
import { answers } from '@/test/scenario-examples'
import { conflict, type Fault, promised } from './scenario-faults'
import { explain, groupText, itemText, stepText } from './scenario-proof'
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
  expect(names.filter((name) => promiseText(name) === name || !explain(name))).toEqual([])
})

test('every group that the runner can find has a text', () => {
  const groups = Object.values(answers.outcomes as Record<string, string[]>).flat()
  expect(groups.length).toBeGreaterThan(80)
  expect(groups.filter((name) => groupText(name) === name)).toEqual([])
})

test('an item says what was compared, and a step what the provider did', () => {
  expect(itemText('screen_matches', { channel: 'sms', name: 'delivered', values: [2960, 2960] })).toBe(
    'SMS, Teslim edildi: sayaçta 2.960, ekranda 2.960',
  )
  expect(itemText('skipped', { channel: 'email', status: 'skipped', reason: 'consent_revoked' })).toBe('Email, Atlandı, İzni kapandı')
  expect(itemText('short_pause', { channel: 'sms', took_ms: 1250 })).toBe('SMS: 1,25 sn')
  expect(itemText('planned_right', { channel: 'sms', name: 'first_question', values: [300_000, 300_020] })).toBe(
    'SMS: sistem 5 dk sonra soracaktı',
  )
  const step = (kind: string, detail: string, code?: string) => stepText({ at: '2026-03-04T09:30:00Z', kind, detail, code }, meta)
  expect(step('requested', 'too_late')).toBe('İstek gitti, arızaya denk geldi (Çok geç işleme)')
  expect(step('accepted', 'undelivered', '30003')).toBe('Provider mesajı kabul etti, ulaşmadı (hata 30003)')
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
    evidence({ promise: 'results_found', result: 'kept', checked: 9, broken: 0, undecided: 0, known: 0, planned_ms: 300_000, groups: [] }),
  ).toBe('9 istek denetlendi, hepsi uygun. Sistem 5 dk bekleyecekti, koşuda 20 saniyeye indirildi.')
})
