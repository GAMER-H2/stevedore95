<script lang="ts">
  import { get } from './lib/api'
  import { session } from './lib/session.svelte'
  import Desktop from './ui/Desktop.svelte'
  import Dialogs from './ui/Dialogs.svelte'
  import Leaving from './ui/Leaving.svelte'
  import Login from './ui/Login.svelte'

  async function check() {
    try {
      const s = await get<Partial<typeof session>>('/session')
      Object.assign(session, s, { ready: true })
    } catch {
      setTimeout(check, 2000)
    }
  }
  check()
  $effect(() => {
    document.title = session.serverName ? `${session.serverName} - Stevedore95` : 'Stevedore95'
  })
</script>

{#if !session.ready}
  <p class="boot">Starting Stevedore95{session.online ? '' : ': waiting for the server'}...</p>
{:else if session.loggedIn}
  <Desktop />
{:else}
  <Login />
{/if}
{#if session.leaving}<Leaving />{/if}
<Dialogs />

<style>
  .boot { padding: 16px; color: #fff; }
</style>
