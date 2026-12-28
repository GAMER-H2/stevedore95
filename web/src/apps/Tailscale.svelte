<script lang="ts">
  // Installs Tailscale, signs in and manages this server's connection. A tab of Settings;
  // it brings everything it needs, so that a setup wizard can show it too.
  import { t, tr } from '../lib/i18n'
  import { get, post } from '../lib/api'
  import { confirm, showError } from '../lib/dialogs.svelte'
  import { date } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import { poll } from '../lib/state.svelte'
  import type { JobView } from '../lib/types'
  import Icon from '../ui/Icon.svelte'

  export interface Tailscale {
    state: 'missing' | 'stopped' | 'signin' | 'approve' | 'off' | 'connecting' | 'on'
    url?: string; version?: string; name?: string; ips: string[]; network?: string; account?: string; expires?: string; devices: number; health: string[]; server?: string
    homeNet?: string; home: Offer; exit: Offer
    /** This browser comes over Tailscale. */
    here: boolean
  }
  interface Offer { on: boolean; allowed: boolean }
  const ADMIN = 'https://login.tailscale.com/admin/machines'

  /** changed hears about every new state, for a wizard that waits for the connection. */
  let { changed }: { changed?: (now: Tailscale) => void } = $props()
  let now = $state<Tailscale | null>(null)
  let error = $state('')
  let busy = $state(false)
  /** Somebody pressed Sign in, and the address is on its way. */
  let asked = $state(false)

  async function load() {
    try {
      now = await get<Tailscale>('/tailscale')
      error = ''
      if (now.state !== 'signin') asked = false
      changed?.(now)
    } catch (e) {
      error = tr((e as Error).message)
    }
  }
  $effect(() => poll(load, 2000))

  async function act(op: string, body: object = {}) {
    busy = true
    try {
      await post('/tailscale/' + op, body)
    } catch (e) {
      asked = false
      showError(e, 'Tailscale')
    }
    await load()
    busy = false
  }
  async function job(op: string) {
    busy = true
    await post<JobView>('/tailscale/' + op).then(follow).catch((e) => showError(e, 'Tailscale'))
    await load()
    busy = false
  }
  const signIn = () => ((asked = true), act('up'))
  /** Leaving cuts off a browser that comes this way. */
  const cut = () => (now?.here ? '\n\n' + t`You are using this desktop over Tailscale right now, so you will lose the connection to it. To get back in, you need to be on the server's own network.` : '')
  async function disconnect() {
    if (!now!.here || (await confirm(t`Disconnect this server from Tailscale?` + cut(), 'Tailscale', t`Disconnect`, 'warning'))) await act('down')
  }
  async function signOut() {
    if (await confirm(t`Sign this server out of Tailscale?\n\nYour other devices can't reach it over Tailscale until somebody signs in again.` + cut(), 'Tailscale', t`Sign out`, 'warning')) await act('signout')
  }
  const offer = (home: boolean, exit: boolean) => act('offer', { home, exit })
  const web = (host: string) => `${location.protocol}//${host.includes(':') ? `[${host}]` : host}${location.port ? ':' + location.port : ''}`
  const states = { missing: t`Not installed`, stopped: t`Not running`, signin: t`Not signed in`, approve: t`Waiting for approval`, off: t`Disconnected`, connecting: t`Connecting...`, on: t`Connected` }
</script>

{#snippet waiting(o: Offer)}
  {#if o.on && !o.allowed && now?.state === 'on'}
    <div class="row wait"><Icon name="warning" /><span class="grow">{t`This still has to be allowed on Tailscale's website: edit the route settings of this server.`}</span>{#if !now.server}<a class="btn" href={ADMIN} target="_blank" rel="noopener">{t`Open website`}</a>{/if}</div>
  {/if}
{/snippet}

<div class="tailscale">
  <p>{t`Tailscale connects your devices privately over the internet, so that you can reach this server from anywhere without opening your router. Install it on your computer and phone too, and sign in with the same account.`}</p>
  {#if error}<p class="note"><Icon name="error" /> {error}</p>{/if}
  {#if !now}{#if !error}<p>{t`Loading...`}</p>{/if}
  {:else}
    <fieldset><legend>{t`Connection`}</legend>
      <div class="form selectable">
        <span>{t`Status:`}</span><b>{states[now.state]}</b>
        {#if now.server}<span>{t`Managed by:`}</span><span>{now.server}</span>{/if}
        {#if now.account}<span>{t`Account:`}</span><span>{now.account}</span>{/if}
        {#if now.state === 'on' || now.state === 'off'}
          {#if now.name}<span>{t`Name:`}</span><a href={web(now.name)} target="_blank" rel="noopener">{now.name}</a>{/if}
          {#if now.ips.length}<span>{t`Address:`}</span><a href={web(now.ips[0]!)} target="_blank" rel="noopener">{now.ips[0]}</a>{/if}
        {/if}
        {#if now.state === 'on'}<span>{t`Other devices:`}</span><span>{now.devices}</span>{/if}
        {#if now.version}<span>{t`Version:`}</span><span>{now.version}</span>{/if}
      </div>
      {#if now.state === 'missing'}
        <p class="gap">{t`It is installed with Tailscale's own installer. You need an account, which you can also create while signing in.`}</p>
        <button disabled={busy} onclick={() => job('install')}>{t`Install Tailscale`}</button>
      {:else if now.state === 'stopped'}
        <div class="row gap"><button disabled={busy} onclick={() => job('start')}>{t`Start Tailscale`}</button></div>
      {:else if now.state === 'signin'}
        {#if now.url && asked}
          <p class="gap">{t`Open this page here or on your phone, and sign in. This window notices when you are done.`}</p>
          <div class="row"><a class="btn default" href={now.url} target="_blank" rel="noopener">{t`Open sign-in page`}</a></div>
          <p class="selectable address">{now.url}</p>
        {:else}<div class="row gap"><button disabled={busy || asked} onclick={signIn}>{asked ? t`Getting the address...` : t`Sign in...`}</button></div>{/if}
      {:else if now.state === 'approve'}
        <div class="row gap"><span class="grow">{t`An admin of your Tailscale network has to approve this server first.`}</span>{#if !now.server}<a class="btn" href={ADMIN} target="_blank" rel="noopener">{t`Open website`}</a>{/if}</div>
      {:else}
        <div class="row gap">{#if now.state === 'off'}<button disabled={busy} onclick={() => act('up')}>{t`Connect`}</button>{:else}<button disabled={busy} onclick={disconnect}>{t`Disconnect`}</button>{/if}<button disabled={busy} onclick={signOut}>{t`Sign out...`}</button></div>
      {/if}
      {#if now.expires && (now.state === 'on' || now.state === 'off')}<p class="muted end">{t`Somebody has to sign in again by ${date(now.expires)}. To avoid that, disable the key expiry of this server on Tailscale's website.`}</p>{/if}
    </fieldset>
    {#if now.state === 'on' || now.state === 'off'}
      <fieldset disabled={busy}><legend>{t`For your other devices`}</legend>
        {#if now.homeNet || now.home.on}
          <label class="check"><input type="checkbox" checked={now.home.on} onchange={(e) => offer(e.currentTarget.checked, now!.exit.on)} />{t`Let them reach everything in this server's network (${now.homeNet ?? ''})`}</label>
          {@render waiting(now.home)}
        {/if}
        <label class="check"><input type="checkbox" checked={now.exit.on} onchange={(e) => offer(now!.home.on, e.currentTarget.checked)} />{t`Let them use the internet through this server (exit node)`}</label>
        {@render waiting(now.exit)}
        <p class="muted end">{t`The server itself can be reached without these.`}</p>
      </fieldset>
      {#each now.health as h (h)}<p class="note"><Icon name="warning" /> {h}</p>{/each}
    {/if}
  {/if}
</div>

<style>
  .gap { margin: 10px 0 8px; } .end { margin: 10px 0 0; } .check + .check, .wait + .check { margin-top: 8px; }
  .wait { margin: 6px 0 0 19px; padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  .note { padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  .address { margin: 8px 0 0; overflow-wrap: anywhere; }
  .btn { color: var(--text); text-decoration: none; } .form > a, .form > span { overflow-wrap: anywhere; min-width: 0; }
</style>
