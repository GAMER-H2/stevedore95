import { expect, test } from 'vitest'
import { indentOf, lineBreakOf, special } from './languages'
import { kindOf } from '../media'

test('server files get a language', () => {
  const of = (p: string, t = '') => special(p, t)
  expect([of('/a/.env'), of('/a/.env.local'), of('/a/prod.env'), of('/x/app.service'), of('/etc/fstab')]).toEqual(Array(5).fill('Properties files'))
  expect([of('/a/Dockerfile'), of('/a/Dockerfile.dev'), of('/a/web.dockerfile')]).toEqual(Array(3).fill('Dockerfile'))
  expect([of('/a/.bashrc'), of('/a/Makefile'), of('/a/run', '#!/usr/bin/env bash\n')]).toEqual(Array(3).fill('Shell'))
  expect(of('/a/run', '#!/usr/bin/python3\n')).toBe('Python')
  expect([of('/etc/nginx/nginx.conf'), of('/a/site.conf', 'server {\n')]).toEqual(['Nginx', 'Nginx'])
  expect(of('/etc/smb.conf', '[global]')).toBe('Properties files')
  expect([of('/a/compose.yaml'), of('/a/notes.txt'), of('/a/README')]).toEqual(['', '', ''])
})

test('indentation and line endings are kept', () => {
  expect(indentOf('a:\n    b: 1')).toBe('    ')
  expect(indentOf('all:\n\techo')).toBe('\t')
  expect([indentOf('a'), indentOf('a\n   odd')]).toEqual(['  ', '  '])
  expect([lineBreakOf('a\r\nb\r\n'), lineBreakOf('a\nb'), lineBreakOf('a\r\nb\nc'), lineBreakOf('\na\r\n')]).toEqual(['\r\n', '\n', '\n', '\n'])
})

test('kinds of file', () => {
  expect(['a.JPG', 'b.mkv', 'c.pdf', 'd.txt', 'png'].map(kindOf)).toEqual(['image', 'video', 'pdf', '', ''])
})
