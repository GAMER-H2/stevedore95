<script lang="ts">
  import { untrack } from 'svelte'
  import { editStack, removeStack, stackAction } from '../lib/actions'
  import { get, post, setToken } from '../lib/api'
  import { dateStyles, dateText } from '../lib/clock'
  import { alert, confirm, showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import { setSize, scale as page } from '../lib/scale.svelte'
  import { SIZES } from '../lib/scale'
  import { isAdmin, session } from '../lib/session.svelte'
  import { refreshApps, saveSettings, server } from '../lib/state.svelte'
  import { roleNames, type JobView, type Settings, type Stack } from '../lib/types'
  import { close, open, openOnce, wm, type Win } from '../lib/wm.svelte'
  import Accounts from './Accounts.svelte'
  import Wallpapers from './Wallpapers.svelte'
  import Sounds from './Sounds.svelte'
  import Shortcuts from './Shortcuts.svelte'
  import { saverNames } from '../lib/savers'
  import Background from '../ui/Background.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'
  import { showMenu } from '../ui/menu.svelte'

  let { win, tab = 'Display' }: { win: Win; tab?: string } = $props()
  const tabs = isAdmin() ? ['Display', 'Screen Saver', 'Windows', 'Keyboard', 'Sounds', 'General', 'Apps', 'Docker', 'Accounts', 'Password', 'About'] : ['Display', 'Screen Saver', 'Windows', 'Keyboard', 'Sounds', 'Password', 'About']
  // svelte-ignore state_referenced_locally
  let form = $state({ ...server.settings! })
  // Settings can also change elsewhere: tiling and pins on the taskbar, a wallpaper from File Explorer.
  let known: Record<string, unknown> = $state.snapshot(server.settings!) as never
  $effect(() => {
    if (!server.settings) return
    const now = $state.snapshot(server.settings) as unknown as Record<string, unknown>
    untrack(() => {
      const to = form as unknown as Record<string, unknown>
      for (const k in now) if (JSON.stringify(now[k]) !== JSON.stringify(known[k])) to[k] = k === 'sounds' ? merged(known[k], now[k], form.sounds) : now[k]
      known = now
    })
  })
  /** New and deleted sounds, without losing choices that weren't applied yet. */
  function merged(old: unknown, now: unknown, mine: Settings['sounds']) {
    const a = (old ?? {}) as Record<string, string>, b = (now ?? {}) as Record<string, string>, out = { ...mine }
    for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) if (a[k] !== b[k]) k in b ? (out[k] = b[k]!) : delete out[k]
    return out
  }
  const scale = $derived(Math.min(170 / wm.area.w, 108 / wm.area.h))
  let size = $state(page.size)
  const dirty = $derived(size !== page.size || JSON.stringify(form) !== JSON.stringify(server.settings))
  const today = new Date(Date.now() + server.skew + (server.stats?.offset ?? 0) * 1000)
  const colours = ['#008080', '#000080', '#3a6ea5', '#004000', '#400040', '#808080', '#000000', '#a05010']
  const patterns = [['none', '(None)'], ['dots', 'Dots'], ['tiles', 'Tiles'], ['bricks', 'Bricks']]

  interface Sys { system: Record<string, string | number>; version: string; root: boolean; docker?: Record<string, string | number>; dockerError?: string }
  let sys = $state<Sys | null>(null)
  $effect(() => void get<Sys>('/system').then((s) => (sys = s), () => {}))

  async function apply(): Promise<boolean> {
    if (size !== page.size) setSize(size)
    try {
      await saveSettings({ ...form })
      form = { ...server.settings! }
      session.serverName = form.serverName
      refreshApps().catch(() => {})
      return true
    } catch (e) {
      showError(e, 'Settings')
      return false
    }
  }

  let checking = $state(false)
  async function check() {
    checking = true
    try {
      const r = await post<{ container: string; available: boolean; error?: string }[]>('/updates')
      await refreshApps()
      const n = r.filter((u) => u.available).length, bad = r.filter((u) => u.error)
      await alert(`${n ? `Updates are available for ${n} container(s).` : 'Everything is up to date.'}${bad.length ? `\n\nCouldn't check ${bad.length}:\n${bad.map((b) => `${b.container}: ${b.error}`).join('\n')}` : ''}`, 'Updates')
    } catch (e) {
      showError(e, 'Updates')
    }
    checking = false
  }
  async function updateAll() {
    for (const s of server.stacks.filter((x) => x.update && x.managed)) if (!(await stackAction(s, 'update'))) return
  }
  const appMenu = (s: Stack) => [
    { label: s.state === 'running' ? 'Restart' : 'Start', disabled: !s.managed, run: () => stackAction(s, s.state === 'running' ? 'restart' : 'up') },
    { label: 'Stop', disabled: !s.managed || s.state === 'down' || s.state === 'stopped', run: () => stackAction(s, 'stop') },
    { label: 'Update', disabled: !s.managed, run: () => stackAction(s, 'update') },
    null,
    { label: 'Edit compose file', disabled: !s.managed, run: () => editStack(s.name) },
    { label: 'Open folder', disabled: !s.managed, run: () => open('explorer', { path: s.dir }) },
    null,
    { label: 'Remove...', disabled: !s.managed, run: () => removeStack(s) },
  ]
  const states = { running: 'Running', partial: 'Partly running', stopped: 'Stopped', down: 'Not started' }

  async function prune() {
    if (!(await confirm('Delete old image versions left behind by updates?\n\nImages that still have a name are kept, even if no container uses them. Your app data is not touched.', 'Clean Up', 'Clean up'))) return
    await post<JobView>('/prune').then(follow, showError)
  }

  let pw = $state({ old: '', password: '', again: '' })
  async function changePassword(e: SubmitEvent) {
    e.preventDefault()
    if (pw.password !== pw.again) return showError("The new passwords don't match.", 'Password')
    try {
      setToken((await post<{ token: string }>('/password', { old: pw.old, password: pw.password })).token)
      pw = { old: '', password: '', again: '' }
      await alert('Your password was changed. Other browsers have been logged off.', 'Password')
    } catch (err) {
      showError(err, 'Password')
    }
  }
</script>

<div class="col settings">
  <div class="tabs" role="tablist">
    {#each tabs as t (t)}<button role="tab" aria-selected={tab === t} class={{ sel: tab === t }} onclick={() => (win.props.tab = t)}>{t}</button>{/each}
  </div>
  <div class="sheet panel" role="tabpanel">
    {#if tab === 'Display' || tab === 'Screen Saver'}
      <div class="preview"><div class="crt"><div class="scr" style:width="{Math.round(wm.area.w * scale)}px" style:height="{Math.round(wm.area.h * scale)}px"><div class="full pattern-{form.pattern}" style:background-color={form.background} style:width="{wm.area.w}px" style:height="{wm.area.h}px" style:scale={scale}>
        <Background look={tab === 'Display' ? { ...form, saver: 'none' } : form} w={wm.area.w} h={wm.area.h} preview /></div></div></div></div>
    {/if}
    {#if tab === 'Display'}
      <Wallpapers bind:form id={win.id} />
      <fieldset><legend>Background colour</legend>
        <div class="row wrap">{#each colours as c (c)}<button class={['swatch', { on: form.background === c }]} style:background={c} aria-label="Colour {c}" onclick={() => (form.background = c)}></button>{/each}
          <label class="row">Other: <input type="color" bind:value={form.background} /></label></div></fieldset>
      <fieldset><legend>Options</legend>
        <div class="form"><label for="p{win.id}">Pattern:</label><select id="p{win.id}" bind:value={form.pattern}>{#each patterns as [v, n] (v)}<option value={v}>{n}</option>{/each}</select></div>
        <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.hideNonWeb} />Only show containers that have a web page</label></fieldset>
      <fieldset><legend>Size</legend>
        <div class="form"><label for="z{win.id}">Size of everything:</label><select id="z{win.id}" bind:value={size}>{#each SIZES as v (v)}<option value={v}>{v * 100}%{v === 1 ? ' (Normal)' : ''}</option>{/each}</select>
          <span class="help">Only for this browser. Zooming the browser works too: both keep text and icons sharp.</span></div></fieldset>
      <fieldset><legend>Clock</legend>
        <div class="form"><label for="k{win.id}">Date:</label><select id="k{win.id}" bind:value={form.clockDate}>{#each Object.keys(dateStyles) as s (s)}<option value={s}>{dateText(today, s) || '(None)'}</option>{/each}</select></div>
        <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.clock24} />24-hour clock</label>
        <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.clockSeconds} />Show seconds</label></fieldset>
    {:else if tab === 'Screen Saver'}
      <fieldset><legend>Effect</legend>
        <select aria-label="Effect" bind:value={form.saver}>{#each saverNames as [v, n] (v)}<option value={v}>{n}</option>{/each}</select>
        <p class="muted" style="margin: 8px 0 0">Plays over the background, behind your icons and windows.</p></fieldset>
      <fieldset disabled={form.saver === 'none'}><legend>When to play</legend>
        <label class="check"><input type="radio" name="s{win.id}" value="always" bind:group={form.saverWhen} />Always</label>
        <div class="row" style="margin-top: 8px"><label class="check"><input type="radio" name="s{win.id}" value="idle" bind:group={form.saverWhen} />After</label>
          <input type="number" aria-label="Minutes" min="1" max="999" style="width: 52px" disabled={form.saverWhen !== 'idle'} bind:value={form.saverMinutes} />minutes without mouse or keyboard</div></fieldset>
      <p class="muted">To save power, effects and video wallpapers pause while windows cover the whole desktop or this browser tab is hidden.</p>
    {:else if tab === 'Windows'}
      <fieldset><legend>Moving and resizing</legend>
        <label class="check"><input type="radio" name="d{win.id}" value="outline" bind:group={form.windowDrag} />Show only an outline, like Windows 95</label>
        <label class="check" style="margin-top: 8px"><input type="radio" name="d{win.id}" value="full" bind:group={form.windowDrag} />Show the window's contents</label></fieldset>
      <fieldset><legend>Auto tiling</legend>
        <label class="check"><input type="checkbox" bind:checked={form.tiling} />Tile windows automatically</label>
        <p class="muted" style="margin: 8px 0 0">Windows fill the screen without overlapping. A new window takes half of the one you are using. Drag a title bar onto another window to swap the two, and drag an edge to resize them. Small dialogs still float.</p></fieldset>
    {:else if tab === 'Keyboard'}<Shortcuts bind:keys={form.keys} />
    {:else if tab === 'Sounds'}<Sounds bind:form id={win.id} />
    {:else if tab === 'General'}
      <fieldset><legend>Server</legend><div class="form">
        <label for="n{win.id}">Name:</label><input id="n{win.id}" type="text" bind:value={form.serverName} />
        <label for="u{win.id}">Terminal account:</label><input id="u{win.id}" type="text" bind:value={form.terminalUser} placeholder="root" />
        <span class="help">The account the Terminal logs in as. Store apps also run as this account where they can.</span></div></fieldset>
      <fieldset><legend>Folders</legend><div class="form">
        <label for="s{win.id}">Apps:</label><input id="s{win.id}" type="text" bind:value={form.stacksDir} />
        <span class="help">One folder per app, each with a compose file. Dockge uses /opt/stacks, so both can share it.</span>
        <label for="m{win.id}">Media:</label><input id="m{win.id}" type="text" bind:value={form.mediaDir} />
        <span class="help">Suggested to apps from the store. Set it to your mergerfs pool.</span></div></fieldset>
    {:else if tab === 'Apps'}
      <div class="row" style="margin-bottom: 8px"><button onclick={() => openOnce('browser')}><Icon name="ie" />Add new app...</button><span class="grow"></span>
        <button disabled={checking} onclick={check}>{checking ? 'Checking...' : 'Check for updates'}</button><button disabled={!server.stacks.some((s) => s.update && s.managed)} onclick={updateAll}>Update all</button></div>
      <div class="sunken applist">
        <table class="list"><thead><tr><th>App</th><th>Status</th><th></th></tr></thead><tbody>
          {#each server.stacks as s (s.name)}
            <tr oncontextmenu={(e) => showMenu(e, appMenu(s))}><td title={s.dir}><AppIcon src={s.icon} size={16} />&nbsp; {s.title}</td>
              <td>{states[s.state]}{s.update ? ', update available' : ''}{s.managed ? '' : ' (file not readable)'}</td>
              <td style="text-align: right"><button class="mini" onclick={(e) => showMenu(e, appMenu(s))}>Actions</button></td></tr>
          {:else}<tr><td colspan="3">No compose apps yet.</td></tr>{/each}
        </tbody></table>
      </div>
    {:else if tab === 'Docker'}
      {#if sys?.docker}
        <fieldset><legend>Docker Engine</legend><div class="form selectable">
          <span>Version:</span><span>{sys.docker.ServerVersion}</span><span>Containers:</span><span>{sys.docker.ContainersRunning} running, {sys.docker.Containers} in total</span>
          <span>Images:</span><span>{sys.docker.Images}</span><span>Data folder:</span><span>{sys.docker.DockerRootDir} ({sys.docker.Driver})</span></div></fieldset>
        <fieldset><legend>Clean up</legend><div class="row"><span class="grow">Old images are left behind after updates.</span><button onclick={prune}>Delete old versions...</button></div></fieldset>
      {:else}<p><Icon name="warning" /> {sys?.dockerError ?? 'Loading...'}</p>{/if}
    {:else if tab === 'Accounts'}<Accounts />
    {:else if tab === 'Password'}
      <form onsubmit={changePassword}><fieldset><legend>Change password</legend><div class="form">
        <label for="o{win.id}">Current:</label><input id="o{win.id}" type="password" bind:value={pw.old} autocomplete="current-password" required />
        <label for="w{win.id}">New:</label><input id="w{win.id}" type="password" bind:value={pw.password} autocomplete="new-password" required />
        <label for="g{win.id}">Confirm new:</label><input id="g{win.id}" type="password" bind:value={pw.again} autocomplete="new-password" required />
        <span></span><span><button>Change password</button></span></div></fieldset></form>
    {:else}
      <div class="row about"><Icon name="logo" size={64} /><div class="selectable"><b>Stevedore95</b><br />Version {sys?.version}<br />Logged on as {session.user?.name} ({roleNames[session.user?.role ?? 'user']})<br /><br />{sys?.system.hostname}<br />{sys?.system.os} ({sys?.system.arch})<br />Kernel {sys?.system.kernel}<br />{sys?.system.cpu || 'Unknown processor'}, {sys?.system.cores} threads<br />{bytes(server.stats?.memTotal ?? 0)} memory</div></div>
      {#if sys && !sys.root}<p class="note"><Icon name="warning" /> Not running as root, so disk, power and some file features won't work.</p>{/if}
      <hr /><p class="muted">Interface font from 98.css, based on "MS Sans Serif" by lou (CC BY-SA 3.0); larger sizes are drawn from Liberation fonts (SIL OFL 1.1). App icons from Dashboard Icons. Not affiliated with Microsoft.</p>
    {/if}
  </div>
  <div class="row end" style="padding-top: 8px"><button class="default" onclick={async () => (!dirty || (await apply())) && close(win)}>OK</button><button onclick={() => close(win)}>Cancel</button><button disabled={!dirty} onclick={apply}>Apply</button></div>
</div>

<style>
  .settings { flex: 1; padding: 8px; }
  .sheet { flex: 1; min-height: 0; overflow: auto; padding: 14px 12px; display: flex; flex-direction: column; }
  .preview { display: grid; place-items: center; margin-bottom: 10px; }
  .crt { padding: 10px 10px 14px; background: var(--face); box-shadow: var(--raised); } .scr { position: relative; display: grid; place-items: center; overflow: hidden; background: #000; }
  .full { position: absolute; }
  .swatch, .swatch:not(:disabled):active { min-width: 0; width: 24px; height: 22px; padding: 0; box-shadow: var(--sunken); } .swatch.on { outline: 2px solid #000; outline-offset: 1px; }
  input[type='color'] { width: 40px; height: 22px; padding: 2px; border: 0; background: #fff; box-shadow: var(--sunken); }
  .applist { flex: 1; min-height: 80px; overflow: auto; padding: 2px; } .mini { min-width: 0; min-height: 18px; padding: 1px 6px; }
  .about { gap: 20px; align-items: flex-start; margin-bottom: 12px; line-height: 1.5; }
  .note { padding: 6px; background: var(--tip); border: 1px solid #000; }
  .pattern-dots { background-image: conic-gradient(from 90deg at 1px 1px, transparent 270deg, #0005 0); background-size: calc(8px * var(--glyph)) calc(8px * var(--glyph)); }
  .pattern-tiles { background-image: linear-gradient(45deg, #0002 25%, transparent 25% 75%, #0002 75%), linear-gradient(45deg, #0002 25%, transparent 25% 75%, #0002 75%); background-size: calc(32px * var(--glyph)) calc(32px * var(--glyph)); background-position: 0 0, calc(16px * var(--glyph)) calc(16px * var(--glyph)); }
  .pattern-bricks { background-image: linear-gradient(#0003 1px, transparent 1px), linear-gradient(90deg, #0003 1px, transparent 1px), linear-gradient(90deg, #0003 1px, transparent 1px); background-size: calc(32px * var(--glyph)) calc(16px * var(--glyph)), calc(32px * var(--glyph)) calc(32px * var(--glyph)), calc(32px * var(--glyph)) calc(32px * var(--glyph)); background-position: 0 0, 0 0, calc(16px * var(--glyph)) calc(16px * var(--glyph)); }
</style>
