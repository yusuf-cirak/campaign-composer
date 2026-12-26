import '@testing-library/jest-dom/vitest'
import { cleanup, configure } from '@testing-library/react'
import { EventSource } from 'eventsource'
import { afterEach } from 'vitest'

// Scenarios play in real time, so waiting for the next state can take a few seconds.
configure({ asyncUtilTimeout: 5_000 })
afterEach(cleanup)

// jsdom has none of these. It draws nothing, so scrolling has nothing to do either.
globalThis.EventSource = class extends EventSource {
  constructor(url: string | URL) {
    // Unlike the browser's own, the package takes no relative address.
    super(new URL(url, location.href))
  }
}
window.matchMedia = (media) => Object.assign(new EventTarget(), { media, matches: false }) as MediaQueryList
window.scrollTo = () => {}
window.scrollBy = () => {}
Element.prototype.scrollIntoView = () => {}
