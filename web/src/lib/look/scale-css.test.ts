import { expect, test } from 'vitest'
import { scaleCss, themeCss } from './scale-css'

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

const at = 'http://server/themes/night/abc/look/theme.css'
test('themes get their files from their own folder only', () => {
  expect(themeCss('a{background:url(a.png)}', at)).toBe('a{background:url("http://server/themes/night/abc/look/a.png")}')
  expect(themeCss("a{background:url('../b 8px.svg')}", at)).toBe('a{background:url("http://server/themes/night/abc/b%208px.svg")}')
  for (const bad of ['http://elsewhere/a.png', '//elsewhere/a.png', '/api/session', '../../../other/x/a.png', 'http://server/themes/nightmare/x.png'])
    expect(themeCss(`a{background:url("${bad}")}`, at)).toBe('a{background:url("")}')
  const drawing = `url("data:image/svg+xml,%3Csvg width='9px'/%3E")`
  expect(themeCss(`a{background:${drawing} 0 8px}`, at)).toBe(`a{background:${drawing} 0 round(calc(8px * var(--k)), 1px)}`)
})
test('themes are scaled, without what they can not use', () => {
  expect(themeCss('@import "x.css"; /* 9px */ :root{--taskbar:30px}', at).trim()).toBe(':root{--taskbar:round(calc(30px * var(--k)), 1px)}')
  expect(themeCss('@media (min-width: 600px){a{gap:4px}}', at)).toBe('@media (min-width: 600px){a{gap:round(calc(4px * var(--k)), 1px)}}')
  expect(themeCss('a::before{content:"8px"}', at)).toBe('a::before{content:"8px"}')
})
