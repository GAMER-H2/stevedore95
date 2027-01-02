<script lang="ts">
  // Updates of Stevedore95 itself, the Docker apps, the programs that were added and the server's system. Other windows
  // only link here.
  import { t } from '../../lib/i18n'
  import { get, put } from '../../lib/api'
  import { setup } from '../../lib/agents'
  import { updateApps, updating as busy } from '../../lib/appUpdates.svelte'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { date } from '../../lib/format'
  import { mayUpdate, shutdown, update } from '../../lib/power'
  import { imageOf, nameOf } from '../../lib/programs'
  import { server } from '../../lib/state.svelte'
  import { never } from '../../lib/storage'
  import type { Updates } from '../../lib/types'
  import { check as look, kinds, type Kind } from '../../lib/updates'
  import { focus, open, wm } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Icon from '../../ui/Icon.svelte'

  let u = $state<Updates | null>(null)
  let checking = $state({ release: false, apps: false, programs: false, packages: false })
  let problems = $state({ release: '', apps: '', programs: '', packages: '' })
  let updating = $state(false)
  const outdated = $derived(server.stacks.filter((s) => s.update))
  const own = $derived(outdated.filter((s) => s.managed))
  /** Everything that was added, with its new version if there is one. */
  const added = $derived(server.programs.map((p) => ({ p, to: u?.programs.find((x) => x.id === p.id)?.to })))
  const newer = $derived(added.filter((x) => x.to))
  const fresh = $derived(newer.length + (u?.agents.length ?? 0))
  // Installing one closes that window long after this one was used.
  const versions = $derived(server.programs.map((p) => p.id + p.version).join())
  $effect(() => void (versions && load().catch(() => {})))
  const security = $derived(u?.packages.filter((p) => p.security).length ?? 0)
  const choices: [number, string][] = [[1, t`Every hour`], [2, t`Every 2 hours`], [4, t`Every 4 hours`], [8, t`Every 8 hours`], [12, t`Every 12 hours`], [24, t`Every day`], [168, t`Every week`], [-1, t`Only when I ask`]]
  const day = 24 * 3600_000
  const old = (iso: string) => never(iso) || Date.now() - Date.parse(iso) > day
  const load = async () => void (u = await get<Updates>('/updater'))

  async function check(what: Kind) {
    if (checking[what]) return
    checking[what] = true
    problems[what] = await look(what)
    await load().catch(() => {})
    checking[what] = false
  }
  const checkAll = () => kinds.forEach(check)
  load().then(() => {
    if (!u) return
    if (old(u.releaseAt)) check('release')
    if (old(u.packagesAt) && !u.upgrading) check('packages')
    if (old(u.appsAt)) check('apps')
    if (old(u.programsAt) && server.programs.length) check('programs')
  }, (e) => showError(e, t`Updater`))

  async function install() {
    const before = u!.version, next = u!.release!.version
    if (!(await confirm(t`Install Stevedore95 ${next}?\n\nThe desktop restarts and is gone for a few seconds. Your apps keep running, and your windows and unsaved text come back. Terminals start again and uploads are cut off.\n\nIf the new version doesn't start, the current one comes back by itself.`, t`Updater`, t`Install`))) return
    const consent = await mayUpdate()
    if (!consent) return
    updating = true
    await update(before, next, consent)
    await load().catch(() => {})
    updating = false
  }
  async function save(change: { manager?: string; every?: number }) {
    await put('/updater', change).catch((e) => showError(e, t`Updater`))
    await load().catch(() => {})
  }
  function upgrade() {
    const there = wm.windows.find((w) => w.app === 'terminal' && w.props.kind === 'upgrade')
    if (there && u!.upgrading) return focus(there)
    open('terminal', { kind: 'upgrade', done: () => check('packages') }, { title: t`System Upgrade` })
    setTimeout(() => load().catch(() => {}), 1500)
  }
</script>

{#snippet problem(text: string)}{#if text}<p class="selectable"><Icon name="warning" /> {text}</p>{/if}{/snippet}

<div class="body col">
  {#if !u}<p>{t`Loading...`}</p>
  {:else}
    <fieldset><legend>Stevedore95</legend>
      <div class="row"><Icon name="computer" size={32} /><div class="grow selectable">
        <div>{t`Installed:`} <b>{u.version}</b></div>
        <div>{#if checking.release}{t`Checking...`}{:else if u.release?.newer}{t`New version:`} <b>{u.release.version}</b>, {date(u.release.published)}{:else if u.release}{t`This is the newest version.`}{:else}{t`Not checked yet.`}{/if}</div></div>
        {#if u.package}<span class="muted">{t`Updated with the system`}</span>{:else}<button disabled={updating || checking.release || !u.release?.newer} onclick={install}>{t`Install...`}</button>{/if}</div>
      {#if u.failed}<p><Icon name="warning" /> {t`${u.failed} didn't start, so the previous version was put back.`}</p>{/if}
      {#if u.release?.newer && u.release.notes}<div class="sunken notes selectable">{u.release.notes}</div>{/if}
      {@render problem(problems.release)}
      {#if u.release}<div class="links"><a href={u.release.page} target="_blank" rel="noreferrer">{t`Release on GitHub`}</a></div>{/if}
    </fieldset>

    <fieldset><legend>{t`Apps`}</legend>
      <div class="row"><Icon name="crate" size={32} /><span class="grow">{checking.apps ? t`Checking...` : outdated.length ? outdated.length === 1 ? t`1 app has an update.` : t`${outdated.length} apps have an update.` : !never(u.appsAt) ? t`All apps are up to date.` : t`Not checked yet.`}</span>
        <button disabled={!own.length || checking.apps} onclick={() => updateApps(own)}>{own.length && own.every((s) => busy(s.name)) ? t`Show` : t`Update all`}</button></div>
      {#each outdated as s (s.name)}<div class="row app"><span class="grow">{s.title}</span>{#if s.managed}<button class="mini" onclick={() => updateApps([s])}>{busy(s.name) ? t`Show` : t`Update`}</button>{:else}<span class="muted">{t`Its compose file can't be read`}</span>{/if}</div>{/each}
      {@render problem(problems.apps)}
    </fieldset>

    {#if added.length || u.agents.length}<fieldset><legend>{t`Programs and themes`}</legend>
      <div class="row"><Icon name="installer" size={32} /><span class="grow">{checking.programs ? t`Checking...` : fresh ? fresh === 1 ? t`1 has an update.` : t`${fresh} have an update.` : !never(u.programsAt) ? t`All of them are up to date.` : t`Not checked yet.`}</span></div>
      {#each newer as { p, to } (p.id)}<div class="row app">{#if p.icon}<AppIcon src={imageOf(p)} size={16} />{/if}<span class="grow">{nameOf(p)} <span class="muted">{t`version ${to} instead of ${p.version}`}</span></span><button class="mini" onclick={() => open('installer', { source: p.source, now: true })}>{t`Update...`}</button></div>{/each}
      {#each u.agents as a (a.id)}<div class="row app"><Icon name="agent" /><span class="grow">{a.name} <span class="muted">{t`version ${a.to} instead of ${a.from}`}</span></span><button class="mini" onclick={() => setup(a.id).then(load)}>{t`Update`}</button></div>{/each}
      {@render problem(problems.programs)}
    </fieldset>{/if}

    <fieldset class="system"><legend>{t`System`}</legend>
      <div class="row"><Icon name="terminal" size={32} /><span class="grow">{u.upgrading ? t`An upgrade is running.` : checking.packages ? t`Checking...` : never(u.packagesAt) ? t`Not checked yet.` : u.packages.length ? security ? t`Packages to install: ${u.packages.length}, ${security} of them for security.` : t`Packages to install: ${u.packages.length}.` : t`The system is up to date.`}</span>
        <button disabled={!u.manager || (!u.upgrading && (checking.packages || !u.packages.length))} onclick={upgrade}>{u.upgrading ? t`Show` : t`Upgrade...`}</button></div>
      {#if u.manager}<div class="row"><label for="pm">{t`Package manager:`}</label><select id="pm" bind:value={() => u!.manager, (manager) => save({ manager })} disabled={u.upgrading}>{#each u.managers as m (m)}<option value={m}>{m}</option>{/each}</select><span class="muted cmd">{u.command}</span></div>
      {:else}<p>{t`This system has no package manager that Stevedore95 knows (${'apt, Nala, aptitude, dnf, zypper, pacman, paru, yay, nixos-rebuild'}).`}</p>{/if}
      <div class="sunken packages"><table class="list"><thead><tr><th>{t`Package`}</th><th>{t`Installed`}</th><th>{t`New`}</th></tr></thead><tbody>
        {#each u.packages as p}<tr><td>{p.name}{p.security ? t` (security)` : ''}</td><td>{p.from || t`new`}</td><td>{p.to}</td></tr>{/each}</tbody></table></div>
      {#if u.reboot}<p class="row"><Icon name="warning" /><span class="grow">{t`Restart the server to finish installing earlier updates.`}</span><button onclick={shutdown}>{t`Restart...`}</button></p>{/if}
      {@render problem(problems.packages)}
    </fieldset>
  {/if}
</div>
{#if u}
  <div class="row foot"><label for="every">{t`Look for updates:`}</label><select id="every" bind:value={() => u!.every, (every) => save({ every })}>{#each choices as [hours, text] (hours)}<option value={hours}>{text}</option>{/each}</select><span class="grow"></span><button disabled={kinds.some((k) => checking[k])} onclick={checkAll}>{t`Check for updates`}</button></div>
{/if}

<style>
  .body { gap: 8px; overflow: auto; } fieldset { margin: 0; } p { margin: 6px 0 0; overflow-wrap: anywhere; }
  .notes { max-height: 110px; overflow: auto; padding: 6px; margin-top: 6px; white-space: pre-wrap; overflow-wrap: anywhere; }
  .foot { flex: none; padding: 8px 10px 10px; } .body { padding-bottom: 0; }
  .links { margin-top: 6px; }
  .app { padding: 3px 0 0 42px; }
  .system { flex: 1 0 200px; display: flex; flex-direction: column; gap: 6px; } .packages { flex: 1; min-height: 80px; overflow: auto; padding: 2px; }
  .cmd { overflow-wrap: anywhere; }
</style>
