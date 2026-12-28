<script lang="ts">
  // The desktop closes, and one window stays, while the server restarts or switches off or Stevedore95 is updated.
  import { t } from '../lib/i18n'
  import { untrack } from 'svelte'
  import Icon from '../ui/Icon.svelte'
  import { get } from '../lib/api'
  import { session } from '../lib/session.svelte'
  import { play } from '../lib/sounds.svelte'
  import { server } from '../lib/state.svelte'
  import { steps } from './steps'

  let gone = $state(0) // when it stopped answering, in seconds
  let waited = $state(0)
  let stage = $state<'desktop' | 'empty' | 'box'>('desktop')
  $effect(() => steps([[150, 1], [600, 2], [1000, () => (stage = 'empty')], [1500, () => (stage = 'box')]]))
  const off = $derived(session.leaving === 'poweroff' && !!gone && waited - gone > 95)
  const look = $derived(({ reboot: { title: t`Restart`, icon: 'logo' }, poweroff: { title: t`Shut Down`, icon: 'shutdown' }, update: { title: t`Updater`, icon: 'update' } } as const)[session.leaving || 'reboot'])
  $effect(() => {
    if (session.leaving === 'update') return // lib/power.ts waits for that
    const before = untrack(() => server.stats?.started)
    const start = Date.now()
    let timer: ReturnType<typeof setTimeout>
    let over = false
    const check = async () => {
      waited = (Date.now() - start) / 1000
      try {
        const s = await get<{ started: number; loggedIn: boolean }>('/session')
        if (over) return
        // Back up again: windows and unsaved text are still here.
        if (s.started !== before) {
          Object.assign(session, { leaving: '', booting: true, loggedIn: s.loggedIn })
          if (s.loggedIn) setTimeout(() => play('startup'), 2200)
          return
        }
        if (waited > 90 && !gone) return void (session.leaving = '') // it was cancelled
      } catch {
        gone ||= waited
      }
      // Apps get up to 90 seconds to stop after Stevedore95 has.
      if (!over) timer = setTimeout(check, 2000)
    }
    timer = setTimeout(check, 2000)
    return () => ((over = true), clearTimeout(timer))
  })
</script>

{#if off}
  <div class="leaving off"><p>{t`It's now safe to turn off`}<br />{t`your server.`}</p></div>
{:else if stage !== 'desktop'}
  <div class="leaving empty">{#if stage === 'box'}<div class="box" role="alertdialog" aria-label={look.title}>
    <div class="title">{look.title}</div>
    <div class="row main"><Icon name={look.icon} size={32} /><div>
      {#if session.leaving === 'update'}<p>{session.step}</p><p class="muted">{t`Your apps keep running, and your open windows come back.`}</p>
      {:else if session.leaving === 'poweroff'}<p>{t`${session.serverName} is shutting down.`}</p><p class="muted">{t`Apps may still be saving, so leave the power on for now.`}</p>
      {:else}<p>{gone ? t`Waiting for ${session.serverName} to come back...` : t`Please wait while ${session.serverName} restarts.`}</p>
        <p class="muted">{t`Your open windows will still be here.`}</p>{#if waited > 240}<p>{t`This is taking longer than usual. Check the server's screen or power.`}</p>{/if}{/if}</div></div>
    <div class="bar"><i></i></div>
  </div>{/if}</div>
{/if}

<style>
  .off, .empty { position: fixed; inset: 0; z-index: 98000; display: grid; place-items: center; }
  .off { background: #000; } .off p { font: 700 clamp(22px, 5vw, 44px)/1.4 var(--web,) Arial, sans-serif; color: #ff8a00; text-align: center; }
  .empty { background: #008080; }
  .box { width: min(360px, 96%); padding: 3px; background: var(--face); box-shadow: var(--window); }
  .title { padding: 2px 4px; background: var(--title); color: var(--title-text); font-weight: 700; }
  .main { gap: 14px; padding: 16px 12px 6px; align-items: flex-start; }
  .bar { margin: 6px 12px 14px; overflow: hidden; } .bar i { width: 30%; animation: slide 2s steps(14) infinite alternate; }
  @keyframes slide { to { translate: 233%; } }
</style>
