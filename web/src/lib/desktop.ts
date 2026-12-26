import type { MenuItem } from '../ui/menu.svelte'
import { containerAction, editStack, launch, logs, properties, removeContainer, removeStack, shell, stackAction, stackOf } from './actions'

export { launch }

export function containerMenu(c: Parameters<typeof launch>[0]): MenuItem[] {
  const up = c.state === 'running'
  const stack = stackOf(c)
  return [
    { label: 'Open', bold: true, run: () => launch(c) },
    null,
    up ? { label: 'Stop', run: () => containerAction(c, 'stop') } : { label: 'Start', run: () => containerAction(c, 'start') },
    { label: 'Restart', disabled: !up, run: () => containerAction(c, 'restart') },
    null,
    { label: 'View log', run: () => logs(c) },
    { label: 'Open terminal', disabled: !up, run: () => shell(c) },
    { label: 'Edit compose file', disabled: !stack?.managed, run: () => stack && editStack(stack.name) },
    { label: c.update ? 'Update (new version available)' : 'Update', disabled: !stack?.managed, run: () => stack && stackAction(stack, 'update') },
    null,
    { label: 'Remove...', disabled: !!stack && !stack.managed, run: () => (stack ? removeStack(stack) : removeContainer(c)) },
    { label: 'Properties', run: () => properties(c) },
  ]
}
