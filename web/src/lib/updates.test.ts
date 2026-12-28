import { expect, test } from 'vitest'
import { symbols } from './updates'

const none = { checked: true, release: '', programs: 0, packages: 0, security: 0, reboot: false }

test('a symbol for each kind of update', () => {
  expect(symbols(none, 0)).toEqual({ icons: ['updated'], text: 'Everything is up to date' })
  expect(symbols({ ...none, checked: false }, 0).icons).toEqual(['update'])
  expect(symbols({ ...none, release: 'v0.2.0', packages: 3 }, 2)).toEqual({
    icons: ['newSelf', 'newApps', 'newSystem'], text: 'Stevedore95 v0.2.0 is available\n2 apps have updates\nSystem packages to upgrade: 3',
  })
  expect(symbols({ ...none, packages: 1, security: 1, reboot: true }, 0)).toEqual({
    icons: ['newSecurity'], text: 'System packages to upgrade: 1, 1 of them for security\nRestart the server to finish installing earlier updates',
  })
})
