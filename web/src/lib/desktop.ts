import { t } from './i18n'
import { isAdmin, session } from './session.svelte'
import type { Container, Stack } from './types'
import type { MenuItem } from '../ui/menu.svelte'
import { containerAction, editStack, launch, logs, properties, removeContainer, removeStack, shell, stackAction, stackOf } from './actions'

export { launch }

export function containerMenu(c: Parameters<typeof launch>[0]): MenuItem[] {
  const up = c.state === 'running'
  const stack = stackOf(c)
  const run = isAdmin() || !!session.user?.runApps
  return [
    { label: t`Open`, bold: true, run: () => launch(c) },
    null,
    up ? { label: t`Stop`, disabled: !run, run: () => containerAction(c, 'stop') } : { label: t`Start`, disabled: !run, run: () => containerAction(c, 'start') },
    { label: t`Restart`, disabled: !up || !run, run: () => containerAction(c, 'restart') },
    ...(isAdmin() ? adminItems(c, up, stack) : []),
  ]
}

function adminItems(c: Container, up: boolean, stack?: Stack): MenuItem[] {
  return [
    null,
    { label: t`View log`, run: () => logs(c) },
    { label: t`Open terminal`, disabled: !up, run: () => shell(c) },
    { label: t`Edit compose file`, disabled: !stack?.managed, run: () => stack && editStack(stack.name) },
    { label: c.update ? t`Update (new version available)` : t`Update`, disabled: !stack?.managed, run: () => stack && stackAction(stack, 'update') },
    null,
    { label: t`Remove...`, disabled: !!stack && !stack.managed, run: () => (stack ? removeStack(stack) : removeContainer(c)) },
    { label: t`Properties`, run: () => properties(c) },
  ]
}
