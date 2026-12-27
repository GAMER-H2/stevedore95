<script lang="ts">
  // Covers the desktop while the server restarts or switches off.
  import { untrack } from 'svelte'
  import Icon from './Icon.svelte'
  import { get } from '../lib/api'
  import { session } from '../lib/session.svelte'
  import { server } from '../lib/state.svelte'

  let gone = $state(0) // when it stopped answering, in seconds
  let waited = $state(0)
  $effect(() => {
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
        if (s.started !== before) return void Object.assign(session, { leaving: '', loggedIn: s.loggedIn })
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

{#if session.leaving === 'poweroff'}
  <div class="off">{#if gone && waited - gone > 95}<p>It's now safe to turn off<br />your server.</p>{:else}<p class="wait">{session.serverName} is shutting down.<br />Apps may still be saving, so leave the power on for now.</p>{/if}</div>
{:else}
  <div class="shade"><div class="box" role="alertdialog" aria-label="Restarting">
    <div class="title">Restart</div>
    <div class="row main"><Icon name="logo" size={32} /><div><p>{gone ? `Waiting for ${session.serverName} to come back...` : `Please wait while ${session.serverName} restarts.`}</p>
      <p class="muted">Your open windows will still be here.</p>{#if waited > 240}<p>This is taking longer than usual. Check the server's screen or power.</p>{/if}</div></div>
    <div class="bar"><i></i></div>
  </div></div>
{/if}

<style>
  .off, .shade { position: fixed; inset: 0; z-index: 98000; display: grid; place-items: center; }
  .off { background: #000; } .off p { font: 700 clamp(22px, 5vw, 44px)/1.4 Arial, sans-serif; color: #ff8a00; text-align: center; } .off .wait { font-size: 18px; color: #c0c0c0; }
  .shade { background: repeating-conic-gradient(#000 0 25%, transparent 0 50%) 0 0 / 2px 2px; }
  .box { width: min(360px, 96%); padding: 3px; background: var(--face); box-shadow: var(--window); }
  .title { padding: 2px 4px; background: var(--title); color: #fff; font-weight: 700; }
  .main { gap: 14px; padding: 16px 12px 6px; align-items: flex-start; }
  .bar { margin: 6px 12px 14px; overflow: hidden; } .bar i { width: 30%; animation: slide 2s steps(14) infinite alternate; }
  @keyframes slide { to { translate: 233%; } }
</style>
