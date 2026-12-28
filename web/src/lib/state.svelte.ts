import { get, put } from './api'
import { session } from './session.svelte'
import type { Cell } from './format'
import type { Container, InstalledProgram, ServerInfo, Settings, Stack, Stats } from './types'

export const server = $state({
  settings: null as Settings | null,
  positions: {} as Record<string, Cell>,
  containers: [] as Container[],
  stacks: [] as Stack[],
  /** Added with the Program Installer. */
  programs: [] as InstalledProgram[],
  appsError: '',
  stats: null as Stats | null,
  /** Server clock minus browser clock, in ms. */
  skew: 0,
})

export async function refreshApps() {
  const r = await get<{ stacks: Stack[]; containers: Container[]; programs: InstalledProgram[]; error?: string }>('/apps')
  server.programs = r.programs
  server.appsError = r.error ?? ''
  if (r.error && server.containers.length) return // keep the icons through a brief Docker restart
  server.stacks = r.stacks
  server.containers = r.containers
}

export const serverInfo = () => get<ServerInfo>('/system')

export async function refreshStats() {
  const before = Date.now()
  const s = await get<Stats>('/stats')
  // The network makes this vary a little, and the clock's seconds must not jump back and forth.
  const skew = s.time - (before + Date.now()) / 2
  if (Math.abs(skew - server.skew) > 500) server.skew = skew
  server.stats = s
  const p = s.power.action
  if (!s.power.at && (p === 'reboot' || p === 'poweroff')) session.leaving = p
}

export async function loadDesktop() {
  const [settings, positions] = await Promise.all([get<Settings>('/settings'), get<Record<string, Cell>>('/positions')])
  server.settings = settings
  server.positions = positions
}

export async function saveSettings(s: Settings) {
  server.settings = await put<Settings>('/settings', s)
}

export async function savePositions(p: Record<string, Cell>) {
  server.positions = p
  await put('/positions', p)
}

/** Runs fn now and then every ms while the page is visible. Returns a stop function. */
export function poll(fn: () => Promise<unknown>, ms: number): () => void {
  let timer: ReturnType<typeof setTimeout>
  let stopped = false
  const tick = async () => {
    if (!document.hidden) await fn().catch(() => {})
    if (!stopped) timer = setTimeout(tick, ms)
  }
  const wake = () => {
    if (document.hidden) return
    clearTimeout(timer)
    tick()
  }
  tick()
  document.addEventListener('visibilitychange', wake)
  return () => {
    stopped = true
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', wake)
  }
}
