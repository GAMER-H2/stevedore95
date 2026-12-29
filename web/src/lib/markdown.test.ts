import { expect, test } from 'vitest'
import { fileLink, inline, markdown, withoutHtml } from './markdown'

test('words', () => {
  expect(inline('a **b `c`** _d_ snake_case_name 2 * 3 * 4')).toEqual(['a ', { kind: 'b', in: ['b ', { kind: 'code', text: 'c' }] }, ' ', { kind: 'i', in: ['d'] }, ' snake_case_name 2 * 3 * 4'])
  expect(inline('``a`b`` \\*no\\*')).toEqual([{ kind: 'code', text: 'a`b' }, ' ', '*', 'no', '*'])
})
test('links only go to web pages', () => {
  expect(inline('[x](https://a.b/c) see https://d.e/f. [y](javascript:alert(1)) [z](src/a.ts)')).toEqual([
    { kind: 'a', to: 'https://a.b/c', in: ['x'] }, ' see ', { kind: 'a', to: 'https://d.e/f', in: ['https://d.e/f'] }, '. ', { kind: 'code', text: 'y' }, ') ', { kind: 'code', text: 'z' }])
})
test('blocks', () => {
  const b = markdown('# Title\nText\nmore\n\n```sh\n# no title\nls\n```\n---\n> quoted\n\n| a | b |\n| --- | :-: |\n| 1 | `x\\|y` |\nend')
  expect(b.map((x) => x.kind)).toEqual(['h', 'p', 'code', 'hr', 'quote', 'table', 'p'])
  expect(b[2]).toEqual({ kind: 'code', text: '# no title\nls', language: 'sh' })
  expect(b[5]).toEqual({ kind: 'table', head: [['a'], ['b']], rows: [[['1'], [{ kind: 'code', text: 'x|y' }]]] })
})
test('lists', () => {
  const b = markdown('Do:\n1. one\n   - in\n   - side\n2. two\n\n   ```\n   code\n     deep\n   ```\n3. three\nstill three\n\nAfter')
  expect(b.map((x) => x.kind)).toEqual(['p', 'list', 'p'])
  const l = b[1] as Extract<(typeof b)[0], { kind: 'list' }>
  expect(l.items.map((i) => i.map((x) => x.kind))).toEqual([['p', 'list'], ['p', 'code'], ['p']])
  expect(l.items[1]![1]).toEqual({ kind: 'code', text: 'code\n  deep', language: '' })
  expect(l.items[2]).toEqual([{ kind: 'p', in: ['three\nstill three'] }])
})
test('code that is still being written', () => expect(markdown('```js\nlet a')).toEqual([{ kind: 'code', text: 'let a', language: 'js' }]))
test('long texts are quick', () => {
  const start = performance.now()
  markdown('* _ ` [ ** '.repeat(3000))
  markdown('- a\n'.repeat(5000))
  expect(performance.now() - start).toBeLessThan(1500)
})
test('descriptions lose pictures and HTML, but not code', () => {
  expect(withoutHtml('<p align="center"><img src="x"></p>\n# A\n[![b](c)](https://d)\nuse `<name>` <b>now</b><br/>x').trim()).toBe('# A\n\nuse `<name>` now\nx')
  expect(withoutHtml('```\n<a href="https://x">y</a>\n```\n<a href="https://x"><b>y</b></a>')).toBe('```\n<a href="https://x">y</a>\n```\n[y](https://x)')
  expect(withoutHtml('<!-- a\nb -->1 < 2 <script>alert(1)</script>')).toBe('1 < 2 alert(1)')
})
test('links to files of the server', () => {
  for (const path of ['/', '/DATA/My Films (1)/100%.mkv', '/a/<b> "c"/\u3000d', '/x/[y].txt']) {
    const [p] = markdown('see ' + fileLink(path.split('/').pop() || '/', path) + ' now')
    expect((p as { in: unknown[] }).in[1]).toMatchObject({ kind: 'file', path })
  }
  expect(markdown('[a](/DATA/My Films) [b](/x) [c](javascript:alert(1))')[0]).toMatchObject({ in: expect.arrayContaining([expect.objectContaining({ kind: 'file', path: '/DATA/My Films' }), expect.objectContaining({ kind: 'file', path: '/x' })]) })
  expect(JSON.stringify(markdown('[c](javascript:alert(1)) [d](//evil.example)'))).not.toMatch(/"kind":"a"/)
})
