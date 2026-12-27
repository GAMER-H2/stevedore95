// The server's time, for the clocks on the desktop.
import { server } from './state.svelte'

export const time = $state({ /** The moment on the server's clock. */ now: Date.now() })

function tick() {
  time.now = Date.now() + server.skew
  setTimeout(tick, 1000 - (time.now % 1000)) // when the server's second changes
}
tick()

/** Shifted into the server's zone, to print as UTC: this is the server's clock, not the browser's. */
export const serverTime = () => new Date(time.now + (server.stats?.offset ?? 0) * 1000)
