import { expect, test } from 'vitest'
import { RATE, Timeline } from './gui-timeline'

const ms = (n: number) => (n * RATE) / 1000
/** Plays pieces of 10 ms that arrive with a delay, in ms. drift is how much faster the sound card runs. */
function play(line: Timeline, count: number, delay: (i: number) => number, drift = 0, from = 0) {
  let end = 0, holes = 0, late = 0
  for (let i = 0; i < count; i++) {
    const now = ms(from + i * 10 + delay(i)) * (1 + drift), at = line.add(480, now)
    if (!at) continue
    if (end && Math.abs(at.at - end) > 0) holes++
    end = at.at + 480 + at.stretch
    late = Math.max(late, at.at - now)
  }
  return { holes, late: late / ms(1) }
}

test('a steady connection has no gaps and little delay', () => {
  const r = play(new Timeline(), 6000, (i) => (i % 7) * 2)
  expect(r.holes).toBe(0)
  expect(r.late).toBeLessThan(75)
})
test('it waits longer on a connection that is not steady, and less again later', () => {
  const line = new Timeline()
  play(line, 20, () => 0, 0, -200)
  play(line, 1000, (i) => (i % 40 < 9 ? 90 - (i % 40) * 10 : 0))
  expect(line.gaps).toBeGreaterThan(0)
  expect(line.gaps).toBeLessThan(5)
  const waits = line.target
  play(line, 6000, () => 0, 0, 10_000)
  expect(line.target).toBeLessThan(waits)
})
test('clocks that differ cause no gaps', () => {
  for (const drift of [0.0003, -0.0003]) {
    const line = new Timeline(), r = play(line, 60_000, () => 0, drift) // ten minutes
    expect([r.holes, line.gaps, line.dropped]).toEqual([0, 0, 0])
    expect(r.late).toBeLessThan(70)
  }
})
test('what comes late does not stay late', () => {
  const line = new Timeline()
  play(line, 100, () => 0)
  play(line, 100, (i) => 1000 - i * 10, 0, 1000) // all at once
  expect(line.dropped).toBeGreaterThan(70)
  expect(play(line, 200, () => 0, 0, 2010).late).toBeLessThan(260)
})
test('a pause is not a gap', () => {
  const line = new Timeline()
  play(line, 10, () => 0)
  line.pause()
  play(line, 10, () => 0, 0, 5000)
  expect(line.gaps).toBe(0)
})
