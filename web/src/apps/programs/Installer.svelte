<script lang="ts">
  // "Program Installer": like Run, but with the address of a program that others made.
  import { t } from '../../lib/i18n'
  import { get, post } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { follow } from '../../lib/jobs.svelte'
  import { aboutOf, nameOf, openSettings, startProgram } from '../../lib/programs'
  import { refreshApps, server } from '../../lib/state.svelte'
  import { useTheme } from '../../lib/look/theme.svelte'
  import { pickTheme } from '../../lib/look/themes'
  import type { JobView, ProgramLook, ThemeView } from '../../lib/types'
  import { close, open, sizeTo, wm, type Win } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, source = '', now = false }: { win: Win; source?: string; now?: boolean } = $props()
  const KEY = 's95-programs'
  const before: string[] = (() => {
    try {
      return JSON.parse(localStorage.getItem(KEY) ?? '[]')
    } catch {
      return []
    }
  })()
  // svelte-ignore state_referenced_locally
  let address = $state(source || (before[0] ?? ''))
  let busy = $state(false)
  let found = $state<ProgramLook | null>(null)
  const m = $derived(found?.manifest)

  function height(h: number) {
    sizeTo(win, undefined, h)
    win.y = Math.max(0, Math.min(win.y, wm.area.h - win.h))
  }
  async function look() {
    if (!address.trim() || busy) return
    busy = true
    try {
      found = await post<ProgramLook>('/programs/look', { source: address })
      localStorage.setItem(KEY, JSON.stringify([address.trim(), ...before.filter((x) => x !== address.trim())].slice(0, 10)))
      height(430)
    } catch (e) {
      showError(e, win.title)
    }
    busy = false
  }
  async function install() {
    busy = true
    const { token, manifest } = found!
    try {
      const job = await post<JobView>('/programs/install', { token })
      close(win)
      if (await follow(job)) {
        await refreshApps()
        if (manifest.theme) return void (await themed(manifest.id, !!found!.current))
        const p = server.programs.find((p) => p.id === manifest.id), done = wm.windows.find((w) => w.app === 'job' && w.props.task.id === job.id)
        if (!p || found!.current) return
        if (done) close(done) // the program itself shows that it worked
        startProgram(p)
      }
    } catch (e) {
      showError(e, win.title)
      back()
    }
  }
  /** A theme isn't started, but used. */
  async function themed(id: string, again: boolean) {
    if (server.settings?.theme === id) return void (await useTheme(id, true))
    openSettings('appearance', 'theme')
    if (again || !(await confirm(t`Use the theme ${nameOf(found!.manifest)} now?`, t`Theme`))) return
    const v = await get<ThemeView>(`/themes/${id}`)
    await pickTheme(id, v.background)
  }
  function back() {
    busy = false
    found = null
    height(164)
  }
  const browse = () => open('folder', { start: address.startsWith('/') ? address : '/', done: (p: string) => (address = p) })
  const kind = $derived(!m ? '' : m.theme ? t`Adds a look for the desktop, which every user can pick in Settings > Appearance` : m.graphical ? t`Opens its own windows in the Viewer` : m.terminal ? t`Runs in a terminal window` : t`Has a window on this desktop`)
  $effect(() => {
    if (now) look()
  })
</script>

{#if !found}
  <form class="body col" onsubmit={(e) => (e.preventDefault(), look())}>
    <div class="row head"><Icon name="installer" size={32} />
      <span class="grow">{t`Type the address of a program or theme for Stevedore95, or its folder on this server, and it will be installed for you.`}</span></div>
    <div class="row"><label for="p{win.id}">{t`Open:`}</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="p{win.id}" class="grow readable" type="text" bind:value={address} disabled={busy} list="l{win.id}" autofocus onfocus={(e) => e.currentTarget.select()} autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="https://github.com/..." />
      <datalist id="l{win.id}">{#each before as b (b)}<option value={b}></option>{/each}</datalist></div>
    <span class="grow"></span>
    <div class="row end"><span class="grow muted">{busy ? t`Getting the program...` : ''}</span><button class="default" disabled={busy || !address.trim()}>{t`OK`}</button><button type="button" onclick={() => close(win)}>{t`Cancel`}</button><button type="button" disabled={busy} onclick={browse}>{t`Browse...`}</button></div>
  </form>
{:else if m}
  <div class="body col">
    <div class="row head"><Icon name="installer" size={32} /><div class="grow selectable"><b>{nameOf(m)}</b> {m.version}{#if m.author}<br />{t`By ${m.author}`}{/if}{#if m.website}<br /><a href={m.website} target="_blank" rel="noopener noreferrer">{m.website}</a>{/if}</div></div>
    {#if aboutOf(m)}<p class="about selectable">{aboutOf(m)}</p>{/if}
    <fieldset><legend>{t`What it does`}</legend><ul>
      {#if found.current}<li>{found.current === m.version ? t`Installs version ${m.version} again` : t`Replaces version ${found.current}`}</li>{/if}
      <li>{kind}</li>
      {#if found.packages?.length}<li>{t`Installs these packages: ${found.packages.join(', ')}`}</li>{/if}
      {#if m.install}<li>{t`Runs the install script below`}</li>{/if}
      {#if m.service}<li>{t`Keeps a service running: ${m.service.command}`}</li>{/if}
      {#if m.graphical || m.terminal}<li>{t`Starts: ${m.graphical || m.terminal}`}</li>{/if}
      {#if !m.theme}<li>{t`Runs as the account ${found.account}`}</li>{/if}
      {#if m.users === 'all' && m.window}<li>{t`Every user can open it`}</li>{/if}
    </ul></fieldset>
    <div class="row warn"><Icon name={m.theme ? 'info' : 'warning'} size={32} /><span class="grow">{m.theme ? t`Themes only have styles and pictures. They can't run anything on the server, or load anything from the internet.` : m.root ? t`This program wants to run as root: it can change everything on this server. Only install it if you trust its author.` : t`Programs can read and change what the account ${found.account} can. Only install it if you trust its author.`}
      {#if found.other}{t`The installed one came from another address: ${found.other}`}{/if}</span></div>
    {#if found.scripts.length}<pre class="sunken grow selectable">{#each found.scripts as s (s.name)}{`# ${s.name === 'install' ? m.install : m.uninstall}\n${s.text.trimEnd()}\n\n`}{/each}</pre>{:else}<span class="grow"></span>{/if}
    <div class="row end"><button onclick={back} disabled={busy}>{t`Back`}</button><button class="default" onclick={install} disabled={busy}>{t`Install`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
  </div>
{/if}

<style>
  .body { gap: 9px; } .head { gap: 12px; align-items: flex-start; } .warn { gap: 12px; }
  fieldset { margin: 0; flex: none; } ul { margin: 0; padding-left: 16px; overflow-wrap: anywhere; } .about { margin: 0; overflow-wrap: anywhere; }
  pre { margin: 0; padding: 5px; overflow: auto; min-height: 60px; }
</style>
