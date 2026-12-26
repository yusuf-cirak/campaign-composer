export const LIVE_TIMINGS = {
  backoff: [1_000, 2_000, 4_000, 8_000, 15_000],
  jitter: 0.2,
  lostAfter: 3_000,
  pollAfterFailures: 3,
  pollEvery: 5_000,
  silence: 35_000,
  hiddenGrace: 10_000,
}

export type LiveTimings = typeof LIVE_TIMINGS
export type LiveStatus = 'connecting' | 'live' | 'lost' | 'paused' | 'final' | 'gone'
export type LiveEvent = 'state' | 'draft' | 'draft_reset'

type Options = {
  url: string
  /** Returns true when no more changes are expected and the connection can end. */
  onEvent: (name: LiveEvent, data: string) => boolean
  /** Reads the state from the API while the stream cannot connect. */
  poll: () => Promise<'ok' | 'final' | 'gone'>
  onStatus: (status: LiveStatus) => void
  timings?: LiveTimings
}

/** Keeps one SSE connection to a campaign alive (D52). Returns a function that ends it. */
export function openLiveConnection({
  url,
  onEvent,
  poll,
  onStatus,
  timings = LIVE_TIMINGS,
}: Options): () => void {
  let source: EventSource | null = null
  let connected = false
  let ended = false
  let failures = 0
  let retries = 0
  let polling = false
  const timers = new Map<string, ReturnType<typeof setTimeout>>()

  function clear(name: string) {
    clearTimeout(timers.get(name))
    timers.delete(name)
  }

  function after(name: string, ms: number, run: () => void) {
    clear(name)
    timers.set(
      name,
      setTimeout(() => {
        timers.delete(name)
        run()
      }, ms),
    )
  }

  function closeSource() {
    source?.close()
    source = null
    connected = false
  }

  function shutDown() {
    closeSource()
    for (const name of [...timers.keys()]) clear(name)
  }

  function end(status?: LiveStatus) {
    if (ended) return
    ended = true
    shutDown()
    document.removeEventListener('visibilitychange', onVisibility)
    if (status) onStatus(status)
  }

  function heard() {
    after('silence', timings.silence, () => {
      dropped()
      reconnect()
    })
  }

  function connect() {
    closeSource()
    clear('retry')
    const current = new EventSource(url)
    source = current
    startLostTimer()
    heard()

    const listen = (name: LiveEvent) =>
      current.addEventListener(name, (event: MessageEvent<string>) => {
        if (source !== current) return
        heard()
        if (name === 'state') up()
        if (onEvent(name, event.data)) end('final')
      })
    listen('state')
    listen('draft')
    listen('draft_reset')
    current.addEventListener('ping', () => {
      if (source === current) heard()
    })
    current.addEventListener('error', () => {
      if (source !== current) return
      dropped()
      // In CONNECTING the browser retries by itself and sends Last-Event-ID. In CLOSED it gave up.
      if (current.readyState === EventSource.CLOSED) reconnect()
    })
  }

  function up() {
    if (connected) return
    connected = true
    failures = 0
    retries = 0
    clear('lost')
    clear('poll')
    onStatus('live')
  }

  function dropped() {
    if (connected) connected = false
    else failures++
    startLostTimer()
    if (failures >= timings.pollAfterFailures && !polling && !timers.has('poll')) void runPoll()
  }

  function startLostTimer() {
    if (!timers.has('lost') && failures === 0) {
      after('lost', timings.lostAfter, () => onStatus('lost'))
    }
  }

  function reconnect() {
    closeSource()
    clear('silence')
    const base = timings.backoff[Math.min(retries, timings.backoff.length - 1)] ?? 0
    retries++
    after('retry', base * (1 + timings.jitter * (Math.random() * 2 - 1)), connect)
  }

  async function runPoll() {
    polling = true
    const result = await poll()
    polling = false
    if (ended || connected || document.hidden) return
    if (result !== 'ok') return end(result)
    after('poll', timings.pollEvery, () => void runPoll())
  }

  function onVisibility() {
    if (document.hidden) {
      after('hidden', timings.hiddenGrace, () => {
        shutDown()
        onStatus('paused')
      })
      return
    }
    clear('hidden')
    if (!source && !timers.has('retry')) {
      failures = 0
      retries = 0
      onStatus('connecting')
      connect()
    }
  }

  document.addEventListener('visibilitychange', onVisibility)
  onStatus('connecting')
  connect()
  if (document.hidden) onVisibility()

  return () => end()
}
