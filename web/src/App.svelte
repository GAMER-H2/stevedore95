<script lang="ts">
  import { t } from './lib/i18n'
  import { get } from './lib/api'
  import { booting } from './lib/reload'
  import { session } from './lib/session.svelte'
  import Boot from './desktop/Boot.svelte'
  import Elsewhere from './desktop/Elsewhere.svelte'
  import Desktop from './desktop/Desktop.svelte'
  import Dialogs from './desktop/Dialogs.svelte'
  import Leaving from './desktop/Leaving.svelte'
  import Login from './desktop/Login.svelte'

  async function check() {
    try {
      const s = await get<Partial<typeof session>>('/session')
      Object.assign(session, s, { ready: true })
    } catch {
      setTimeout(check, 2000)
    }
  }
  check()
  session.booting = booting()
  $effect(() => {
    document.title = session.serverName ? t`${session.serverName} - Stevedore95` : 'Stevedore95'
  })
</script>

{#if !session.ready}
  <p class="boot">{session.online ? t`Starting Stevedore95...` : t`Starting Stevedore95: waiting for the server...`}</p>
{:else if session.elsewhere}
  <Elsewhere />
{:else if session.loggedIn}
  <div class="desk" inert={!!session.leaving || session.booting}><Desktop /></div>
{:else}
  <Login />
{/if}
{#if session.leaving}<Leaving />{/if}
{#if session.booting}<Boot />{/if}
<Dialogs />

<style>
  .desk { display: contents; }
  .boot { padding: 16px; color: #fff; }
</style>
