<script lang="ts">
  // The Start menu of Windows 95: one list, with the rest of the programs next to it.
  import { launch } from '../lib/actions'
  import { t } from '../lib/i18n'
  import { logoff, shutdown } from '../lib/power'
  import { openSettings, pinItem, programs, type Program } from '../lib/programs'
  import { isAdmin, session } from '../lib/session.svelte'
  import { server } from '../lib/state.svelte'
  import { wm } from '../lib/windows/wm.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'
  import { showMenu } from '../ui/menu.svelte'
  import Wordmark from '../ui/Wordmark.svelte'

  let { within, pick, big, more = $bindable() }: { within: (p: Program) => boolean; pick: (run: () => unknown) => void; big: 16 | 32; more: boolean } = $props()
  const entries = $derived<(Program | null)[]>([
    ...programs().filter((p) => !within(p)),
    null,
    { id: '', label: t`Search...`, icon: 'search', run: () => (wm.search = '') },
    { id: '', label: t`Log Off ${session.user?.name ?? ''}...`, icon: 'logoff', run: logoff },
    ...(isAdmin() ? [{ id: '', label: t`Shut Down...`, icon: 'shutdown' as const, run: shutdown }] : []),
  ])
  /** A long list grows upwards, or its end would be below the screen. */
  function rise(el: HTMLElement) {
    if (el.offsetHeight > el.parentElement!.offsetHeight) Object.assign(el.style, { top: 'auto', bottom: '0' })
  }
</script>

<nav class="start panel">
  <div class="side"><div class="word"><Wordmark /></div><Icon name="logo" /></div>
  <div class="entries">
    <button class={{ open: more }} aria-expanded={more} onclick={(e) => (more = (e as unknown as PointerEvent).pointerType === 'mouse' || !more)} onpointerenter={(e) => e.pointerType === 'mouse' && (more = true)}>
      <Icon name="programs" size={big} /><span class="grow">{t`Programs`}</span><svg class="px" width="4" height="7"><path d="M0 0h1v1h1v1h1v1h1v1H3v1H2v1H1v1H0z" fill="currentColor" /></svg>
    </button>
    {#each entries as e, i (i)}
      {#if e}<button onclick={() => pick(e.run)} onpointerenter={(ev) => ev.pointerType === 'mouse' && (more = false)} oncontextmenu={(ev) => (e.id ? showMenu(ev, [{ label: t`Open`, bold: true, run: () => pick(e.run) }, null, pinItem(e.id)]) : ev.preventDefault())}><Icon name={e.icon} size={big} />{e.label}</button>{:else}<hr />{/if}
    {/each}
  </div>
  {#if more}
    <div class="programs panel" {@attach rise}>
      {#each programs().filter(within) as p (p.id)}
        <button onclick={() => pick(p.run)} oncontextmenu={(e) => showMenu(e, [{ label: t`Open`, bold: true, run: () => pick(p.run) }, null, pinItem(p.id)])}>{#if p.image}<AppIcon src={p.image} size={16} />{:else}<Icon name={p.icon} />{/if}{p.label}</button>
      {/each}<hr />
      {#each server.containers.filter((c) => c.web) as c (c.id)}
        <button class={{ dim: c.state !== 'running' }} onclick={() => pick(() => launch(c))}><AppIcon src={c.icon} size={16} />{c.title}</button>
      {:else}<button disabled>{t`(No apps yet)`}</button>{/each}
      {#if isAdmin()}<hr />
      <button onclick={() => pick(() => openSettings('apps'))}><Icon name="programs" />{t`Add/Remove Programs`}</button>{/if}
    </div>
  {/if}
</nav>

<style>
  .start { position: absolute; width: max-content; min-width: 208px; max-width: calc(100% - 4px); left: 2px; bottom: calc(var(--taskbar) - 3px); display: flex; padding: 3px; box-shadow: var(--window); }
  .side { width: 22px; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 6px; padding-bottom: 4px; background: linear-gradient(#000080, #1084d0); color: #c0c0c0; }
  /* Turned to read upwards: the box is as high as the lettering is long. */
  .word { position: relative; width: 16px; height: 123px; } .word :global(.wordmark) { position: absolute; left: 0; bottom: 0; width: 123px; height: 16px; transform-origin: 0 100%; transform: translateX(16px) rotate(-90deg); } .word :global(.n95) { fill: #fff; }
  .entries { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .entries button { overflow: hidden; }
  .entries button, .programs button { width: 100%; justify-content: flex-start; text-align: left; background: none; box-shadow: none; outline: 0; min-height: 36px; padding: 2px 10px 2px 6px; gap: 9px; }
  :global(.h450) .entries button { min-height: 22px; }
  .programs button { min-height: 22px; padding: 3px 18px 3px 6px; }
  .entries button:hover, .entries button:focus-visible, .entries button.open, .programs button:hover:not(:disabled), .programs button:focus-visible { background: var(--select); color: var(--select-text); }
  .programs { position: absolute; left: calc(100% - 4px); top: 0; min-width: 160px; padding: 3px; box-shadow: var(--window); max-height: calc(var(--vh) - 60px); overflow-y: auto; }
  :global(.w420) .programs { left: 60px; }
</style>
