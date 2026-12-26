import { FetchInterceptor } from '@mswjs/interceptors/fetch/web'
import { defineNetwork, InterceptorSource } from 'msw/experimental'
import { afterAll, afterEach, beforeAll } from 'vitest'

/**
 * The pretend backend of the tests. Not `setupServer`: that one answers over a fake socket, and
 * Node's fetch throws an uncaught error when a stream is closed on it (ADR 0026).
 */
export const server = defineNetwork({
  // The package types its browser and Node halves as unrelated classes.
  sources: [new InterceptorSource({ interceptors: [new FetchInterceptor() as never] })],
  handlers: [],
  onUnhandledFrame: 'error',
  context: { quiet: true },
})

beforeAll(() => server.enable())
afterEach(() => server.resetHandlers())
afterAll(() => server.disable())
