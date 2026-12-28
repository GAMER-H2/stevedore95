// Picking a theme, for Settings and the Program Installer.
import { server, saveSettings } from '../state.svelte'
import { theme } from './theme.svelte'

/** The colour of the desktop belongs to the theme, unless the user picked another one. */
export const backgroundFor = (now: string, before: string, next: string) => (now.toLowerCase() === before.toLowerCase() ? next : now)

export const pickTheme = (id: string, background: string) =>
  saveSettings({ ...server.settings!, theme: id, background: backgroundFor(server.settings!.background, theme.background, background) })
