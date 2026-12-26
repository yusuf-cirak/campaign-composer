import { createContext, use, useEffect, useState } from 'react'

/** Server time minus this computer's time, in milliseconds. A wrong local clock changes nothing. */
export const ServerClock = createContext(0)

/** Milliseconds left until an instant the server named, never below zero. Updates every second. */
export function useTimeLeft(until: string): number {
  const offset = use(ServerClock)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const tick = () => setNow(Date.now())
    tick()
    const timer = setInterval(tick, 1_000)
    // Hidden tabs tick rarely; the first look after coming back must already be right.
    document.addEventListener('visibilitychange', tick)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', tick)
    }
  }, [])
  return Math.max(0, Date.parse(until) - (now + offset))
}
