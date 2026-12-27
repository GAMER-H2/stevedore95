// When to play the pieces of a sound that come over the network: as soon as possible, but without gaps.
export const RATE = 48000
const ms = (n: number) => (n * RATE) / 1000
const LEAST = ms(45), MOST = ms(250)

/** Counts in samples. */
export class Timeline {
  private next = 0
  private playing = false
  /** How far ahead the pieces really are, on average. */
  private lead = 0
  private calm = 0
  /** How far ahead of the speakers it should be. It grows on a connection that isn't steady. */
  target = LEAST
  gaps = 0
  dropped = 0

  add(length: number, now: number): { at: number; stretch: number } | null {
    let ahead = this.next - now
    if (!this.playing || ahead < ms(3)) {
      if (this.playing) {
        this.gaps++
        this.calm = 0
        this.target = Math.min(this.target * 1.5, MOST)
      }
      this.playing = true
      this.next = Math.ceil(now + this.target)
      this.lead = ahead = this.target
    } else if (ahead > this.target + ms(120)) {
      this.dropped++ // came late, all at once: rather leave something out than be behind from now on
      return null
    }
    this.lead += (ahead - this.lead) / 50
    if (++this.calm % 500 === 0) this.target = Math.max(LEAST, this.target - ms(5))
    // The clocks of the server and the sound card differ a little. A few samples more or less can't be heard.
    const off = this.lead - this.target
    const stretch = -Math.max(-4, Math.min(4, Math.trunc(off / ms(15)))) || 0
    const at = this.next
    this.next += length + stretch
    return { at, stretch }
  }
  /** Nothing follows for now, so there is nothing to wait for. */
  pause() {
    this.playing = false
  }
}
