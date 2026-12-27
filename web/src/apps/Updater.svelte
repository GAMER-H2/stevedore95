<script lang="ts">
  // Updates of Stevedore95 itself, the Docker apps and the server's system.
  import { get, post, put } from '../lib/api'
  import { stackAction } from '../lib/actions'
  import { alert, confirm, showError } from '../lib/dialogs.svelte'
  import { date } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import { shutdown } from '../lib/power'
  import { server } from '../lib/state.svelte'
  import { never } from '../lib/storage'
  import type { JobView, Stack, Updates } from '../lib/types'
  import { check as look, type Kind } from '../lib/updates'
  import { focus, open, wm } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'

  let u = $state<Updates | null>(null)
  let checking = $state({ release: false, apps: false, packages: false })
  let problems = $state({ release: '', apps: '', packages: '' })
  let updating = $state(false)
  const outdated = $derived(server.stacks.filter((s) => s.update))
  const own = $derived(outdated.filter((s) => s.managed))
  const security = $derived(u?.packages.filter((p) => p.security).length ?? 0)
  const choices: [number, string][] = [[1, 'Every hour'], [2, 'Every 2 hours'], [4, 'Every 4 hours'], [8, 'Every 8 hours'], [12, 'Every 12 hours'], [24, 'Every day'], [168, 'Every week'], [-1, 'Only when I ask']]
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
  const checkAll = () => (check('release'), check('apps'), check('packages'))
  load().then(() => {
    if (!u) return
    if (old(u.releaseAt)) check('release')
    if (old(u.packagesAt) && !u.upgrading) check('packages')
    if (old(u.appsAt)) check('apps')
  }, (e) => showError(e, 'Updater'))

  async function install() {
    const before = u!.version, next = u!.release!.version
    if (!(await confirm(`Install Stevedore95 ${next}?\n\nThe desktop restarts and is gone for a few seconds. Your apps keep running. Open terminals and uploads are cut off.\n\nIf the new version doesn't start, the current one comes back by itself.`, 'Updater', 'Install'))) return
    updating = true
    try {
      if (await follow(await post<JobView>('/updater/install'))) {
        // Long enough for a version that has to be undone.
        for (const end = Date.now() + 60_000; Date.now() < end; ) {
          await new Promise((r) => setTimeout(r, 2000))
          await load().catch(() => {})
          if (u!.version !== before) {
            await alert(`Stevedore95 is now ${u!.version}. The page reloads to show it.`, 'Updater')
            return location.reload()
          }
          if (u!.failed) break
        }
        await alert(u!.failed ? `${u!.failed} didn't start, so ${u!.version} was put back. Your settings are unchanged.` : 'Stevedore95 is taking long to restart. Reload this page in a minute.', 'Updater', 'warning')
      }
    } catch (e) {
      showError(e, 'Updater')
    }
    updating = false
  }
  async function updateApps(list: Stack[]) {
    for (const s of list) if (!(await stackAction(s, 'update'))) return
  }
  async function save(change: { manager?: string; every?: number }) {
    await put('/updater', change).catch((e) => showError(e, 'Updater'))
    await load().catch(() => {})
  }
  function upgrade() {
    const there = wm.windows.find((w) => w.app === 'terminal' && w.props.kind === 'upgrade')
    if (there && u!.upgrading) return focus(there)
    open('terminal', { kind: 'upgrade', done: () => check('packages') }, { title: 'System Upgrade' })
    setTimeout(() => load().catch(() => {}), 1500)
  }
</script>

{#snippet problem(text: string)}{#if text}<p class="selectable"><Icon name="warning" /> {text}</p>{/if}{/snippet}

<div class="body col">
  {#if !u}<p>Loading...</p>
  {:else}
    <fieldset><legend>Stevedore95</legend>
      <div class="row"><Icon name="computer" size={32} /><div class="grow selectable">
        <div>Installed: <b>{u.version}</b></div>
        <div>{#if checking.release}Checking...{:else if u.release?.newer}New version: <b>{u.release.version}</b>, {date(u.release.published)}{:else if u.release}This is the newest version.{:else}Not checked yet.{/if}</div></div>
        {#if u.package}<span class="muted">Updated with the system</span>{:else}<button disabled={updating || checking.release || !u.release?.newer} onclick={install}>Install...</button>{/if}</div>
      {#if u.failed}<p><Icon name="warning" /> {u.failed} didn't start, so the previous version was put back.</p>{/if}
      {#if u.release?.newer && u.release.notes}<div class="sunken notes selectable">{u.release.notes}</div>{/if}
      {@render problem(problems.release)}
      {#if u.release}<div class="links"><a href={u.release.page} target="_blank" rel="noreferrer">Release on GitHub</a></div>{/if}
    </fieldset>

    <fieldset><legend>Apps</legend>
      <div class="row"><Icon name="crate" size={32} /><span class="grow">{checking.apps ? 'Checking...' : outdated.length ? `${outdated.length} ${outdated.length === 1 ? 'app has' : 'apps have'} an update.` : !never(u.appsAt) ? 'All apps are up to date.' : 'Not checked yet.'}</span>
        <button disabled={!own.length || checking.apps} onclick={() => updateApps(own)}>Update all</button></div>
      {#each outdated as s (s.name)}<div class="row app"><span class="grow">{s.title}</span>{#if s.managed}<button class="mini" onclick={() => updateApps([s])}>Update</button>{:else}<span class="muted">Its compose file can't be read</span>{/if}</div>{/each}
      {@render problem(problems.apps)}
    </fieldset>

    <fieldset class="system"><legend>System</legend>
      <div class="row"><Icon name="terminal" size={32} /><span class="grow">{u.upgrading ? 'An upgrade is running.' : checking.packages ? 'Checking...' : never(u.packagesAt) ? 'Not checked yet.' : u.packages.length ? `${u.packages.length} ${u.packages.length === 1 ? 'package' : 'packages'} to install${security ? `, ${security} for security` : ''}.` : 'The system is up to date.'}</span>
        <button disabled={!u.manager || (!u.upgrading && (checking.packages || !u.packages.length))} onclick={upgrade}>{u.upgrading ? 'Show' : 'Upgrade...'}</button></div>
      {#if u.manager}<div class="row"><label for="pm">Package manager:</label><select id="pm" bind:value={() => u!.manager, (manager) => save({ manager })} disabled={u.upgrading}>{#each u.managers as m (m)}<option value={m}>{m}</option>{/each}</select><span class="muted cmd">{u.command}</span></div>
      {:else}<p>No supported package manager was found. Stevedore95 knows apt, Nala and aptitude.</p>{/if}
      <div class="sunken packages"><table class="list"><thead><tr><th>Package</th><th>Installed</th><th>New</th></tr></thead><tbody>
        {#each u.packages as p (p.name)}<tr><td>{p.name}{p.security ? ' (security)' : ''}</td><td>{p.from || 'new'}</td><td>{p.to}</td></tr>{/each}</tbody></table></div>
      {#if u.reboot}<p class="row"><Icon name="warning" /><span class="grow">Restart the server to finish installing earlier updates.</span><button onclick={shutdown}>Restart...</button></p>{/if}
      {@render problem(problems.packages)}
    </fieldset>
  {/if}
</div>
{#if u}
  <div class="row foot"><label for="every">Look for updates:</label><select id="every" bind:value={() => u!.every, (every) => save({ every })}>{#each choices as [hours, text] (hours)}<option value={hours}>{text}</option>{/each}</select><span class="grow"></span><button disabled={checking.release || checking.apps || checking.packages} onclick={checkAll}>Check for updates</button></div>
{/if}

<style>
  .body { gap: 8px; overflow: auto; } fieldset { margin: 0; } p { margin: 6px 0 0; overflow-wrap: anywhere; }
  .notes { max-height: 110px; overflow: auto; padding: 6px; margin-top: 6px; white-space: pre-wrap; overflow-wrap: anywhere; }
  .foot { flex: none; padding: 8px 10px 10px; } .body { padding-bottom: 0; }
  .links { margin-top: 6px; }
  .app { padding: 3px 0 0 42px; } .mini { min-width: 0; min-height: 0; padding: 1px 6px; }
  .system { flex: 1 0 200px; display: flex; flex-direction: column; gap: 6px; } .packages { flex: 1; min-height: 80px; overflow: auto; padding: 2px; }
  .cmd { overflow-wrap: anywhere; }
</style>
