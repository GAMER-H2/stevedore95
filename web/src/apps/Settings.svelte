<script lang="ts">
  import { choose, languages, own, t } from '../lib/i18n'
  import { untrack } from 'svelte'
  import { editStack, removeStack, stackAction } from '../lib/actions'
  import { get, post, setToken } from '../lib/api'
  import { dateStyles, dateText } from '../lib/clock'
  import { alert, confirm, showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import { setSize, scale as page } from '../lib/scale.svelte'
  import { imageOf, nameOf, programLog, removeProgram, startProgram } from '../lib/programs'
  import { reload } from '../lib/reload'
  import { SIZES } from '../lib/scale'
  import { isAdmin, session } from '../lib/session.svelte'
  import { refreshApps, saveSettings, server } from '../lib/state.svelte'
  import { roleNames, type InstalledProgram, type JobView, type Settings, type Stack } from '../lib/types'
  import { close, open, openOnce, wm, type Win } from '../lib/wm.svelte'
  import Accounts from './Accounts.svelte'
  import Wallpapers from './Wallpapers.svelte'
  import Sounds from './Sounds.svelte'
  import Shortcuts from './Shortcuts.svelte'
  import Themes from './Themes.svelte'
  import Tailscale from './Tailscale.svelte'
  import { saverNames } from '../lib/savers'
  import Background from '../ui/Background.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'
  import { showMenu } from '../ui/menu.svelte'

  let { win, tab: wanted }: { win: Win; tab?: string } = $props()
  const tabs = isAdmin() ? [t`Display`, t`Theme`, t`Screen Saver`, t`Windows`, t`Keyboard`, t`Sounds`, t`General`, t`Apps`, t`Docker`, 'Tailscale', t`Accounts`, t`Password`, t`About`] : [t`Display`, t`Theme`, t`Screen Saver`, t`Windows`, t`Keyboard`, t`Sounds`, t`Accounts`, t`Password`, t`About`]
  const tab = $derived(tabs.includes(wanted!) ? wanted! : tabs[0]!) // the name was in another language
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
  const patterns = [['none', t`(None)`], ['dots', t`Dots`], ['tiles', t`Tiles`], ['bricks', t`Bricks`]]

  const programMenu = (p: InstalledProgram) => [
    { label: t`Open`, bold: true, run: () => startProgram(p) },
    null,
    { label: t`Look for a New Version`, run: () => open('installer', { source: p.source, now: true }) },
    ...(p.service ? [{ label: t`View log`, run: () => programLog(p) }] : []),
    null,
    { label: t`Remove...`, run: () => removeProgram(p) },
  ]

  interface Sys { system: Record<string, string | number>; version: string; root: boolean; docker?: Record<string, string | number>; dockerError?: string }
  let sys = $state<Sys | null>(null)
  $effect(() => void get<Sys>('/system').then((s) => (sys = s), () => {}))

  async function apply(): Promise<boolean> {
    if (size !== page.size) setSize(size)
    try {
      await saveSettings({ ...form })
      form = { ...server.settings! }
      session.serverName = form.serverName
      if (choose(form.language) && !reload()) throw new Error(t`There is too much unsaved text to keep. Save it, then reload the page.`)
      refreshApps().catch(() => {})
      return true
    } catch (e) {
      showError(e, t`Settings`)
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
      await alert(`${n ? t`Updates are available for ${n} container(s).` : t`Everything is up to date.`}${bad.length ? t`\n\nCouldn't check ${bad.length}:\n${bad.map((b) => `${b.container}: ${b.error}`).join('\n')}` : ''}`, t`Updates`)
    } catch (e) {
      showError(e, t`Updates`)
    }
    checking = false
  }
  async function updateAll() {
    for (const s of server.stacks.filter((x) => x.update && x.managed)) if (!(await stackAction(s, 'update'))) return
  }
  const appMenu = (s: Stack) => [
    { label: s.state === 'running' ? t`Restart` : t`Start`, disabled: !s.managed, run: () => stackAction(s, s.state === 'running' ? 'restart' : 'up') },
    { label: t`Stop`, disabled: !s.managed || s.state === 'down' || s.state === 'stopped', run: () => stackAction(s, 'stop') },
    { label: t`Update`, disabled: !s.managed, run: () => stackAction(s, 'update') },
    null,
    { label: t`Edit compose file`, disabled: !s.managed, run: () => editStack(s.name) },
    { label: t`Open folder`, disabled: !s.managed, run: () => open('explorer', { path: s.dir }) },
    null,
    { label: t`Remove...`, disabled: !s.managed, run: () => removeStack(s) },
  ]
  const states = { running: t`Running`, partial: t`Partly running`, stopped: t`Stopped`, down: t`Not started` }

  async function prune() {
    if (!(await confirm(t`Delete old image versions left behind by updates?\n\nImages that still have a name are kept, even if no container uses them. Your app data is not touched.`, t`Clean Up`, t`Clean up`))) return
    await post<JobView>('/prune').then(follow, showError)
  }

  let pw = $state({ old: '', password: '', again: '' })
  async function changePassword(e: SubmitEvent) {
    e.preventDefault()
    if (pw.password !== pw.again) return showError(t`The new passwords don't match.`, t`Password`)
    try {
      setToken((await post<{ token: string }>('/password', { old: pw.old, password: pw.password })).token)
      pw = { old: '', password: '', again: '' }
      await alert(t`Your password was changed. Other browsers have been logged off.`, t`Password`)
    } catch (err) {
      showError(err, t`Password`)
    }
  }

  /** With tabs in two rows, the row of the chosen one is in front. */
  function front(el: HTMLElement) {
    void [tab, win.w]
    const see = () => {
      el.classList.remove('turn')
      const sel = el.querySelector<HTMLElement>('.sel'), last = el.lastElementChild as HTMLElement
      el.classList.toggle('turn', !!sel && sel.offsetTop + sel.offsetHeight / 2 < last.offsetTop)
    }
    see()
    const o = new ResizeObserver(see)
    o.observe(el)
    return () => o.disconnect()
  }
</script>

<div class="col settings">
  <div class="tabs" role="tablist" {@attach front}>
    {#each tabs as x (x)}<button role="tab" aria-selected={tab === x} class={{ sel: tab === x }} onclick={() => (win.props.tab = x)}>{x}</button>{/each}
  </div>
  <div class="sheet panel" role="tabpanel">
    {#if tab === t`Display` || tab === t`Screen Saver`}
      <div class="preview"><div class="crt"><div class="scr" style:width="{Math.round(wm.area.w * scale)}px" style:height="{Math.round(wm.area.h * scale)}px"><div class="full pattern-{form.pattern}" style:background-color={form.background} style:width="{wm.area.w}px" style:height="{wm.area.h}px" style:scale={scale}>
        <Background look={tab === t`Display` ? { ...form, saver: 'none' } : form} w={wm.area.w} h={wm.area.h} preview /></div></div></div></div>
    {/if}
    {#if tab === t`Display`}
      <fieldset class="readable"><legend>{t`Language`}</legend>
        <select aria-label="Language" bind:value={form.language}><option value="">{t`Automatic: ${languages[own()]!.name}`}</option>{#each Object.entries(languages) as [id, l] (id)}<option value={id}>{l.name}</option>{/each}</select></fieldset>
      <Wallpapers bind:form id={win.id} />
      <fieldset><legend>{t`Background colour`}</legend>
        <div class="row wrap">{#each colours as c (c)}<button class={['swatch', { on: form.background === c }]} style:background={c} aria-label={t`Colour ${c}`} onclick={() => (form.background = c)}></button>{/each}
          <label class="row">{t`Other:`} <input type="color" bind:value={form.background} /></label></div></fieldset>
      <fieldset><legend>{t`Options`}</legend>
        <div class="form"><label for="p{win.id}">{t`Pattern:`}</label><select id="p{win.id}" bind:value={form.pattern}>{#each patterns as [v, n] (v)}<option value={v}>{n}</option>{/each}</select></div>
        <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.hideNonWeb} />{t`Only show containers that have a web page`}</label></fieldset>
      <fieldset><legend>{t`Size`}</legend>
        <div class="form"><label for="z{win.id}">{t`Size of everything:`}</label><select id="z{win.id}" bind:value={size}>{#each SIZES as v (v)}<option value={v}>{v * 100}%{v === 1 ? t` (Normal)` : ''}</option>{/each}</select>
          <span class="help">{t`Only for this browser. Zooming the browser works too: both keep text and icons sharp.`}</span></div></fieldset>
      <fieldset><legend>{t`Clock`}</legend>
        <div class="form"><label for="k{win.id}">{t`Date:`}</label><select id="k{win.id}" bind:value={form.clockDate}>{#each Object.keys(dateStyles) as s (s)}<option value={s}>{dateText(today, s) || t`(None)`}</option>{/each}</select></div>
        <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.clock24} />{t`24-hour clock`}</label>
        <label class="check" style="margin-top: 8px"><input type="checkbox" bind:checked={form.clockSeconds} />{t`Show seconds`}</label></fieldset>
    {:else if tab === t`Screen Saver`}
      <fieldset><legend>{t`Effect`}</legend>
        <select aria-label={t`Effect`} bind:value={form.saver}>{#each saverNames as [v, n] (v)}<option value={v}>{n}</option>{/each}</select>
        <p class="muted" style="margin: 8px 0 0">{t`Plays over the background, behind your icons and windows.`}</p></fieldset>
      <fieldset disabled={form.saver === 'none'}><legend>{t`When to play`}</legend>
        <label class="check"><input type="radio" name="s{win.id}" value="always" bind:group={form.saverWhen} />{t`Always`}</label>
        <div class="row" style="margin-top: 8px"><label class="check"><input type="radio" name="s{win.id}" value="idle" bind:group={form.saverWhen} />{t`After`}</label>
          <input type="number" aria-label={t`Minutes`} min="1" max="999" style="width: 52px" disabled={form.saverWhen !== 'idle'} bind:value={form.saverMinutes} />{t`minutes without mouse or keyboard`}</div></fieldset>
      <p class="muted">{t`To save power, effects and video wallpapers pause while windows cover the whole desktop or this browser tab is hidden.`}</p>
    {:else if tab === t`Windows`}
      <fieldset><legend>{t`Moving and resizing`}</legend>
        <label class="check"><input type="radio" name="d{win.id}" value="theme" bind:group={form.windowDrag} />{t`As the theme does it`}</label>
        <label class="check" style="margin-top: 8px"><input type="radio" name="d{win.id}" value="frame" bind:group={form.windowDrag} />{t`Show only an outline, like Windows 95`}</label>
        <label class="check" style="margin-top: 8px"><input type="radio" name="d{win.id}" value="full" bind:group={form.windowDrag} />{t`Show the window's contents`}</label></fieldset>
      <fieldset><legend>{t`Auto tiling`}</legend>
        <label class="check"><input type="checkbox" bind:checked={form.tiling} />{t`Tile windows automatically`}</label>
        <p class="muted" style="margin: 8px 0 0">{t`Windows fill the screen without overlapping. A new window takes half of the one you are using. Drag a title bar onto another window to swap the two, and drag an edge to resize them. Small dialogs still float.`}</p></fieldset>
    {:else if tab === t`Keyboard`}<Shortcuts bind:keys={form.keys} />
    {:else if tab === t`Sounds`}<Sounds bind:form id={win.id} />
    {:else if tab === t`General`}
      <fieldset><legend>{t`Server`}</legend><div class="form">
        <label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={form.serverName} />
        <label for="u{win.id}">{t`Terminal account:`}</label><input id="u{win.id}" type="text" bind:value={form.terminalUser} placeholder="root" />
        <span class="help">{t`The account the Terminal logs in as. Store apps also run as this account where they can.`}</span></div></fieldset>
      <fieldset><legend>{t`Folders`}</legend><div class="form">
        <label for="s{win.id}">{t`Apps:`}</label><input id="s{win.id}" type="text" bind:value={form.stacksDir} />
        <span class="help">{t`One folder per app, each with a compose file. Dockge uses /opt/stacks, so both can share it.`}</span>
        <label for="m{win.id}">{t`Media:`}</label><input id="m{win.id}" type="text" bind:value={form.mediaDir} />
        <span class="help">{t`Suggested to apps from the store. Set it to your mergerfs pool.`}</span></div></fieldset>
    {:else if tab === t`Apps`}
      <div class="row" style="margin-bottom: 8px"><button onclick={() => openOnce('browser')}><Icon name="ie" />{t`Add new app...`}</button><button onclick={() => openOnce('installer')}><Icon name="installer" />{t`Add program...`}</button><span class="grow"></span>
        <button disabled={checking} onclick={check}>{checking ? t`Checking...` : t`Check for updates`}</button><button disabled={!server.stacks.some((s) => s.update && s.managed)} onclick={updateAll}>{t`Update all`}</button></div>
      <div class="sunken applist">
        <table class="list"><thead><tr><th>{t`App`}</th><th>{t`Status`}</th><th></th></tr></thead><tbody>
          {#each server.stacks as s (s.name)}
            <tr oncontextmenu={(e) => showMenu(e, appMenu(s))}><td title={s.dir}><AppIcon src={s.icon} size={16} />&nbsp; {s.title}</td>
              <td>{states[s.state]}{s.update ? t`, update available` : ''}{s.managed ? '' : t` (file not readable)`}</td>
              <td style="text-align: right"><button class="mini" onclick={(e) => showMenu(e, appMenu(s))}>{t`Actions`}</button></td></tr>
          {:else}<tr><td colspan="3">{t`No compose apps yet.`}</td></tr>{/each}
          {#each server.programs.filter((p) => !p.theme) as p (p.id)}
            <tr oncontextmenu={(e) => showMenu(e, programMenu(p))}><td title={p.source}><AppIcon src={imageOf(p)} size={16} />&nbsp; {nameOf(p)}</td>
              <td>{p.state && p.state !== 'running' ? t`Program ${p.version}, its service isn't running` : t`Program ${p.version}`}</td>
              <td style="text-align: right"><button class="mini" onclick={(e) => showMenu(e, programMenu(p))}>{t`Actions`}</button></td></tr>
          {/each}
        </tbody></table>
      </div>
    {:else if tab === t`Docker`}
      {#if sys?.docker}
        <fieldset><legend>{t`Docker Engine`}</legend><div class="form selectable">
          <span>{t`Version:`}</span><span>{sys.docker.ServerVersion}</span><span>{t`Containers:`}</span><span>{t`${sys.docker.ContainersRunning} running, ${sys.docker.Containers} in total`}</span>
          <span>{t`Images:`}</span><span>{sys.docker.Images}</span><span>{t`Data folder:`}</span><span>{sys.docker.DockerRootDir} ({sys.docker.Driver})</span></div></fieldset>
        <fieldset><legend>{t`Clean up`}</legend><div class="row"><span class="grow">{t`Old images are left behind after updates.`}</span><button onclick={prune}>{t`Delete old versions...`}</button></div></fieldset>
      {:else}<p><Icon name="warning" /> {sys?.dockerError ?? t`Loading...`}</p>{/if}
    {:else if tab === t`Theme`}<Themes {form} />
    {:else if tab === 'Tailscale'}<Tailscale />
    {:else if tab === t`Accounts`}<Accounts />
    {:else if tab === t`Password`}
      <form onsubmit={changePassword}><fieldset><legend>{t`Change password`}</legend><div class="form">
        <label for="o{win.id}">{t`Current:`}</label><input id="o{win.id}" type="password" bind:value={pw.old} autocomplete="current-password" required />
        <label for="w{win.id}">{t`New:`}</label><input id="w{win.id}" type="password" bind:value={pw.password} autocomplete="new-password" required />
        <label for="g{win.id}">{t`Confirm new:`}</label><input id="g{win.id}" type="password" bind:value={pw.again} autocomplete="new-password" required />
        <span></span><span><button>{t`Change password`}</button></span></div></fieldset></form>
    {:else}
      <div class="row about"><Icon name="logo" size={64} /><div class="selectable"><b>Stevedore95</b><br />{t`Version ${sys?.version}`}<br />{t`Logged on as ${session.user?.name} (${roleNames[session.user?.role ?? 'user']})`}<br /><br />{sys?.system.hostname}<br />{sys?.system.os} ({sys?.system.arch})<br />{t`Kernel ${sys?.system.kernel}`}<br />{t`${sys?.system.cpu || t`Unknown processor`}, ${sys?.system.cores} threads`}<br />{t`${bytes(server.stats?.memTotal ?? 0)} memory`}</div></div>
      {#if sys && !sys.root}<p class="note"><Icon name="warning" /> {t`Not running as root, so disk, power and some file features won't work.`}</p>{/if}
      <hr /><p class="muted">{t`Interface font from 98.css, based on "MS Sans Serif" by lou (CC BY-SA 3.0); larger sizes are drawn from Liberation fonts (SIL OFL 1.1). App icons from Dashboard Icons. Not affiliated with Microsoft.`}</p><p class="muted">{t`Japanese, Chinese and Korean letters are from Fusion Pixel Font and GNU Unifont, and the symbols of the Wingdings language are drawn from Noto Sans Symbols (all SIL OFL 1.1).`}</p><p class="muted">{t`The themes use DejaVu Sans, and Selawik by Microsoft (SIL OFL 1.1), where Tahoma and Segoe UI aren't installed. All their icons were drawn for Stevedore95.`}</p>
    {/if}
  </div>
  <div class="row end" style="padding-top: 8px"><button class="default" onclick={async () => (!dirty || (await apply())) && close(win)}>{t`OK`}</button><button onclick={() => close(win)}>{t`Cancel`}</button><button disabled={!dirty} onclick={apply}>{t`Apply`}</button></div>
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
  .note { padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
</style>
