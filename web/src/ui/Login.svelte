<script lang="ts">
  import { get, post, setToken } from '../lib/api'
  import { session } from '../lib/session.svelte'
  import Icon from './Icon.svelte'
  let name = $state('')
  let password = $state('')
  let again = $state('')
  let code = $state('')
  let error = $state('')
  let busy = $state(false)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    if (session.setup && password !== again) return void (error = "The passwords don't match.")
    busy = true
    error = ''
    try {
      const { token } = await post<{ token: string }>(session.setup ? '/setup' : '/login', { code, name, password })
      setToken(token)
      Object.assign(session, await get<Partial<typeof session>>('/session'), { fresh: true })
    } catch (err) {
      error = (err as Error).message
    }
    busy = false
  }
</script>

<main>
  <form class="box" onsubmit={submit}>
    <div class="title">{session.setup ? 'Welcome to Stevedore95' : `Log on to ${session.serverName || 'Stevedore95'}`}</div>
    <div class="main">
      <img src="/icon.svg" width="48" height="48" alt="" />
      <div class="grow">
        {#if session.setup}
          <p>Create the first account. It becomes the owner, with control of the whole server.</p>
          <p class="muted">The setup code was shown by the installer. To see it again, run:<br /><code class="selectable">sudo journalctl -u stevedore95 | grep "Setup code"</code></p>
        {:else if session.naming}
          <p>Stevedore95 now has user accounts. Choose a user name, and type your current password. This account becomes the owner.</p>
        {:else}
          <p>Type your user name and password to log on.</p>
        {/if}
        <div class="form">
          {#if session.setup}<label for="code">Setup code:</label><input id="code" type="text" bind:value={code} autocomplete="off" required />{/if}
          <label for="name">User name:</label>
          <!-- svelte-ignore a11y_autofocus -->
          <input id="name" type="text" bind:value={name} autocomplete="username" autocapitalize="off" spellcheck="false" maxlength="32" autofocus={!session.setup} required />
          <label for="pw">Password:</label>
          <input id="pw" type="password" bind:value={password} autocomplete={session.setup ? 'new-password' : 'current-password'} required />
          {#if session.setup}<label for="pw2">Confirm:</label><input id="pw2" type="password" bind:value={again} autocomplete="new-password" required />{/if}
        </div>
        {#if error}<p class="error" role="alert"><Icon name="error" /> {error}</p>{/if}
      </div>
      <button class="default" disabled={busy}>OK</button>
    </div>
  </form>
</main>

<style>
  main { height: 100%; display: grid; place-items: center; }
  .box { width: min(460px, 100vw); padding: 3px; background: var(--face); box-shadow: var(--window); }
  .title { padding: 2px 4px; background: var(--title); color: #fff; font-weight: 700; }
  .main { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 14px; padding: 14px 12px; }
  .grow { flex-basis: 220px; }
  code { font-size: 12px; overflow-wrap: anywhere; }
  .error { margin: 10px 0 0; }
</style>
