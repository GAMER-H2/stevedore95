import { expect, test } from 'vitest'
import { scaleCss } from '../../scale-css'

test('lengths follow the size, thin lines do not', () => {
  expect(scaleCss('a { padding: 1px 8px -4px; }')).toBe('a { padding: 1px round(calc(8px * var(--k)), 1px) round(calc(-4px * var(--k)), 1px); }')
  expect(scaleCss('margin-top: 8px')).toBe('margin-top: round(calc(8px * var(--k)), 1px)')
  expect(scaleCss('a { width: calc(100% - 8px); }')).toBe('a { width: calc(100% - round(calc(8px * var(--k)), 1px)); }')
})
test('small drawings have a size of their own', () => expect(scaleCss('a{width:calc(7px * var(--glyph))}')).toBe('a{width:calc(7px * var(--glyph))}'))
test('letters keep their exact size, and lines of text whole pixels', () =>
  expect(scaleCss("a{font:11px/14px 'W95'}")).toBe("a{font:calc(11px * var(--k))/round(calc(14px * var(--k)), 1px) 'W95'}"))
test('leaves pictures and other values alone', () => {
  for (const css of ['a { background: url("data:image/svg+xml,%3Csvg width=\'9px\'/%3E") no-repeat; }', 'a { color: #fff; z-index: 10; width: 50%; }', '--k: 1']) expect(scaleCss(css)).toBe(css)
})
