<script lang="ts">
  // The Start menu of later Windows versions, for themes: programs on the left, places on the right. With "xp" the
  // rest of the programs open next to it, with "7" they take the place of the first ones.
  import { t } from '../lib/i18n'
  import { launch } from '../lib/actions'
  import { logoff, shutdown } from '../lib/power'
  import { openSettings, pinItem, program, programs, type Program } from '../lib/programs'
  import { isAdmin, session } from '../lib/session.svelte'
  import { server } from '../lib/state.svelte'
  import { theme } from '../lib/look/theme.svelte'
  import { wm } from '../lib/windows/wm.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Face from '../ui/Face.svelte'
  import Icon from '../ui/Icon.svelte'
  import { showMenu } from '../ui/menu.svelte'
  import Wordmark from '../ui/Wordmark.svelte'

  let { within, pick, big, more = $bindable() }: { within: (p: Program) => boolean; pick: (run: () => unknown) => void; big: 16 | 32; more: boolean } = $props()
  const seven = $derived(theme.startMenu === '7')
  const aside = new Set(['files', 'computer', 'settings', 'tasks'])
  const left = $derived(programs().filter((p) => !within(p) && !aside.has(p.id)))
  const right = $derived(['computer', 'files', 'sharing', 'tasks', 'settings'].map(program).filter(Boolean))
  const menu = (e: MouseEvent, p: Program) => showMenu(e, [{ label: t`Open`, bold: true, run: () => pick(p.run) }, null, pinItem(p.id)])
  /** With the mouse, the list opens next to the menu without a click. */
  let timer = 0
  function over(e: PointerEvent, on: boolean) {
    clearTimeout(timer)
    if (seven || e.pointerType !== 'mouse' || more === on) return
    // The way to the list leads over other things, so it stays open for a moment.
    if (on) more = true
    else timer = window.setTimeout(() => (more = false), 500)
  }
  $effect(() => () => clearTimeout(timer))
</script>

{#snippet rest()}
  {#each programs().filter((p) => within(p) && p.id !== 'sharing') as p (p.id)}
    <button onclick={() => pick(p.run)} oncontextmenu={(e) => menu(e, p)}>{#if p.image}<AppIcon src={p.image} size={16} />{:else}<Icon name={p.icon} />{/if}<span>{p.label}</span></button>
  {/each}<hr />
  {#each server.containers.filter((c) => c.web) as c (c.id)}
    <button class={{ dim: c.state !== 'running' }} onclick={() => pick(() => launch(c))}><AppIcon src={c.icon} size={16} /><span>{c.title}</span></button>
  {:else}<button disabled>{t`(No apps yet)`}</button>{/each}
  {#if isAdmin()}<hr /><button onclick={() => pick(() => openSettings('apps'))}><Icon name="programs" /><span>{t`Add/Remove Programs`}</span></button>{/if}
{/snippet}

<nav class="start columns s{theme.startMenu}">
  <div class="head"><button class="face" title={t`Change picture...`} aria-label={t`Change picture...`} onclick={() => pick(() => openSettings('accounts'))}><Face user={session.user} size={32} /></button><b>{session.user?.name}</b>{#if !seven}<span class="brand"><Wordmark /></span>{/if}</div>
  <div class="both">
    <div class="left">
      {#if seven && more}<div class="list whole">{@render rest()}</div>
      {:else}<div class="list">{#each left as p (p.id)}<button onclick={() => pick(p.run)} onpointerenter={(e) => over(e, false)} oncontextmenu={(e) => menu(e, p)}><Icon name={p.icon} size={big} /><span>{p.label}</span></button>{/each}</div>{/if}
      <hr />
      <button class={['more', { open: more }]} aria-expanded={more} onclick={(e) => (more = !seven && (e as unknown as PointerEvent).pointerType === 'mouse' ? true : !more)} onpointerenter={(e) => over(e, true)}><span>{seven && more ? t`Back` : t`All Programs`}</span><i class={{ back: seven && more }}></i></button>
      {#if seven}<button class="ask" onclick={() => pick(() => (wm.search = ''))}><span>{t`Search programs and files`}</span><Icon name="search" /></button>{/if}
    </div>
    <div class="right">
      {#each right as p (p.id)}<button onclick={() => pick(p.run)} onpointerenter={(e) => over(e, false)} oncontextmenu={(e) => menu(e, p)}><Icon name={p.icon} size={big === 32 && !seven ? 24 : 16} /><span>{p.label}</span></button>{/each}
      <hr />
      {#if !seven}<button onclick={() => pick(() => (wm.search = ''))} onpointerenter={(e) => over(e, false)}><Icon name="search" size={big === 32 ? 24 : 16} /><span>{t`Search`}</span></button>{/if}
      <button onclick={() => pick(() => openSettings('appearance', 'theme'))} onpointerenter={(e) => over(e, false)}><Icon name="desktop" size={big === 32 && !seven ? 24 : 16} /><span>{t`Theme`}</span></button>
      {#if seven}<span class="brand"><Wordmark /></span>{/if}
    </div>
  </div>
  <div class="foot">
    <button onclick={() => pick(logoff)}><Icon name="logoff" size={seven ? 16 : 24} /><span>{t`Log Off`}</span></button>
    {#if isAdmin()}<button onclick={() => pick(shutdown)}><Icon name="shutdown" size={seven ? 16 : 24} /><span>{t`Shut Down`}</span></button>{/if}
  </div>
  {#if more && !seven}<!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="programs panel" onpointerenter={(e) => over(e, true)}>{@render rest()}</div>{/if}
</nav>

<style>
  nav { position: absolute; left: 0; bottom: var(--taskbar); display: flex; flex-direction: column; width: 384px; max-width: 100%; max-height: calc(var(--vh) - var(--taskbar)); background: var(--face); box-shadow: var(--window); }
  .head { display: flex; align-items: center; gap: 8px; flex: none; padding: 8px; } .head b { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .brand { flex: none; } .brand :global(.wordmark) { width: 108px; height: 16px; }
  .both { display: flex; flex: 1; min-height: 0; } .left, .right { display: flex; flex-direction: column; flex: 1 1 50%; min-width: 0; padding: 6px; }
  .face { width: auto; min-height: 0; padding: 0; flex: none; }
  .left { background: var(--field); color: var(--field-text); }
  .list { flex: 1; min-height: 0; overflow: auto; }
  button { width: 100%; min-width: 0; min-height: 24px; justify-content: flex-start; padding: 3px 6px; gap: 8px; text-align: left; background: none; box-shadow: none; outline: 0; }
  .list:not(.whole) button { min-height: 38px; }
  .right button { min-height: 32px; } .list span, .right span { white-space: normal; }
  :global(.h450) .right button, :global(.h450) .list button { min-height: 22px; }
  span { overflow: hidden; text-overflow: ellipsis; } .face, .brand { overflow: visible; }
  button:hover:not(:disabled), button:focus-visible, button.open { background: var(--select); color: var(--select-text); }
  .more { flex: none; justify-content: flex-end; font-weight: 700; } i { width: 0; height: 0; border: 5px solid transparent; border-left-color: currentColor; border-right: 0; } i.back { rotate: 180deg; }
  .ask { flex: none; justify-content: space-between; margin-top: 6px; background: var(--field); color: var(--muted); box-shadow: var(--sunken); }
  .foot { display: flex; flex: none; justify-content: flex-end; gap: 6px; padding: 6px; } .foot button { width: auto; }
  .programs { position: absolute; left: calc(50% - 8px); bottom: 44px; min-width: 200px; padding: 3px; max-height: calc(var(--vh) - 90px); overflow-y: auto; }
  :global(.w420) .programs { left: 40px; }
</style>
