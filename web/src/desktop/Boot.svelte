<script lang="ts">
  // The start-up screen, after the server or Stevedore95 has restarted. The desktop then comes back in steps.
  import { session } from '../lib/session.svelte'
  import Icon from '../ui/Icon.svelte'
  import { steps } from './steps'
  import Wordmark from '../ui/Wordmark.svelte'
  let covered = $state(true)
  $effect(() => steps([
    [0, 2], // the windows and the taskbar wait
    [2200, () => (covered = false)],
    [2600, 1],
    [3000, () => (session.booting = false)],
  ]))
</script>

{#if covered}
  <div class="boot"><div class="mid"><Icon name="logo" size={128} /><Wordmark /></div><div class="track"><i></i></div></div>
{/if}

<style>
  .boot { position: fixed; inset: 0; z-index: 98000; display: grid; place-items: center; background: #5b9bd8 url('./clouds.jpg') center / cover; }
  .mid { display: grid; justify-items: end; gap: 0; width: min(497px, 90%); color: #000; } .mid :global(.wordmark) { width: 91%; justify-self: start; }
  .track { position: absolute; inset: auto 0 0; height: 12px; overflow: hidden; background: #000080; }
  .track i { position: absolute; inset: 0 -100% 0 0; background: linear-gradient(90deg, #000080, #6ab4ff, #000080) 0 0 / 25% 100%; animation: run 1.6s linear infinite; }
  @keyframes run { to { translate: -25%; } }
</style>
