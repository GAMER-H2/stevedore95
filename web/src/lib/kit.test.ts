import { expect, test } from 'vitest'
import { forFrame } from './kit'

test('lengths fit a page that is zoomed as a whole', () => {
  expect(forFrame('a{height:round(calc(23px * var(--k)), 1px);outline:1px dotted}')).toBe('a{height:calc(round(23px * var(--zoom), 1px) / var(--zoom));outline:calc(1px / var(--zoom)) dotted}')
  expect(forFrame('a{box-shadow:inset -1px -1px #000}')).toBe('a{box-shadow:inset calc(-1px / var(--zoom)) calc(-1px / var(--zoom)) #000}')
  expect(forFrame('a{font:calc(11px * var(--k))/round(calc(14px * var(--k)), 1px) x}')).toBe('a{font:calc(11px * var(--k))/calc(round(14px * var(--zoom), 1px) / var(--zoom)) x}')
  expect(forFrame("a{background:url(\"data:x width='1px'\")}")).toContain("width='1px'")
  expect(forFrame('a{padding:calc(round(calc(3px * var(--k)), 1px) + 1px) 0}')).toBe('a{padding:calc(calc(round(3px * var(--zoom), 1px) / var(--zoom)) + calc(1px / var(--zoom))) 0}')
})
