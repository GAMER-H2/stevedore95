<script lang="ts">
  import { t } from '../lib/i18n'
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
    if (session.setup && password !== again) return void (error = t`The passwords don't match.`)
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

<main class="login">
  <form class="box" onsubmit={submit}>
    <div class="title">{session.setup ? t`Welcome to Stevedore95` : t`Log on to ${session.serverName || 'Stevedore95'}`}</div>
    <div class="main">
      <Icon name="logo" size={32} />
      <div class="grow">
        {#if session.setup}
          <p>{t`Create the first account. It becomes the owner, with control of the whole server.`}</p>
          <p class="muted">{t`The setup code was shown by the installer. To see it again, run:`}<br /><code class="selectable">sudo journalctl -u stevedore95 | grep "Setup code"</code></p>
        {:else if session.naming}
          <p>{t`Stevedore95 now has user accounts. Choose a user name, and type your current password. This account becomes the owner.`}</p>
        {:else}
          <p>{t`Type your user name and password to log on.`}</p>
        {/if}
        <div class="form">
          {#if session.setup}<label for="code">{t`Setup code:`}</label><input id="code" type="text" bind:value={code} autocomplete="off" required />{/if}
          <label for="name">{t`User name:`}</label>
          <!-- svelte-ignore a11y_autofocus -->
          <input id="name" type="text" bind:value={name} autocomplete="username" autocapitalize="off" spellcheck="false" maxlength="32" autofocus={!session.setup} required />
          <label for="pw">{t`Password:`}</label>
          <input id="pw" type="password" bind:value={password} autocomplete={session.setup ? 'new-password' : 'current-password'} required />
          {#if session.setup}<label for="pw2">{t`Confirm:`}</label><input id="pw2" type="password" bind:value={again} autocomplete="new-password" required />{/if}
        </div>
        {#if error}<p class="error" role="alert"><Icon name="error" /> {error}</p>{/if}
      </div>
      <button class="default" disabled={busy}>{t`OK`}</button>
    </div>
  </form>
</main>

<style>
  main { height: 100%; display: grid; place-items: center; }
  .box { width: min(460px, 100%); padding: 3px; background: var(--face); box-shadow: var(--window); }
  .title { padding: 2px 4px; background: var(--title); color: var(--title-text); font-weight: 700; }
  .main { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 14px; padding: 14px 12px; }
  .grow { flex-basis: 220px; }
  code { overflow-wrap: anywhere; }
  .error { margin: 10px 0 0; }
</style>
