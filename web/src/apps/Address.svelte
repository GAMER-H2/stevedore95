<script lang="ts">
  // Gives the server an address that stays the same. The old one comes back by itself
  // unless this page reaches the server at the new one.
  import { t, tr } from '../lib/i18n'
  import { get, post } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import type { AddressChange, NetworkStatus } from '../lib/types'
  import Icon from '../ui/Icon.svelte'
  let { net, refresh }: { net: NetworkStatus | null; refresh: () => Promise<unknown> } = $props()
  const uid = $props.id()

  const main = $derived(net?.links.find((l) => l.main))
  let address = $state(''), gateway = $state(''), dns = $state('')
  let filled = false
  $effect(() => {
    if (filled || !main) return
    filled = true
    address = main.address ?? ''
    gateway = main.gateway ?? ''
    dns = (main.dns.length ? main.dns : [gateway]).join(', ')
  })

  let step = $state<'' | 'trying' | 'open' | 'kept' | 'undone'>('')
  /** With two cards connected, the other one may be the way to the internet after the change. */
  const shown = $derived(step === 'kept' ? address.trim() : (main?.address ?? address))
  let why = $state(''), link = $state('')
  /** The old address is gone after the change, and a request to it would hang for long. */
  const soon = <T,>(p: Promise<T>) => Promise.race([p, new Promise<never>((_, no) => setTimeout(() => no(new Error()), 4000))])

  async function save() {
    const old = main!.address
    let c: AddressChange
    step = 'trying'
    try {
      c = await post<AddressChange>('/network/fix', { link: main!.name, prefix: main!.prefix, address: address.trim(), gateway: gateway.trim(), dns: dns.split(/[\s,]+/).filter(Boolean) })
    } catch (e) {
      step = ''
      showError(e, t`Fixed Address`)
      return
    }
    // Only a page that isn't at the old address can go on asking there.
    const moves = address.trim() !== old && location.hostname === old
    link = `${location.protocol}//${address.trim()}${location.port ? ':' + location.port : ''}/api/network/keep/${c.token}`
    if (moves) step = 'open'
    for (const end = Date.now() + 180_000; Date.now() < end; await new Promise((r) => setTimeout(r, 1500))) {
      try {
        const now = await soon(get<NetworkStatus>('/network'))
        if (now.change?.applied) {
          if (!moves) await soon(post('/network/keep'))
          continue
        }
        if (now.change) continue
        why = now.undone && now.undone !== 'time' ? tr(now.undone) : ''
        step = now.undone ? 'undone' : 'kept'
        await refresh()
        return
      } catch {
        // on its way to the new address
      }
    }
    if (!moves) step = 'undone'
  }
</script>

<b>{t`A fixed address`}</b>
{#if step === 'kept' || (!step && main && !main.dynamic)}
  <p class="ok"><Icon name="info" size={32} /> <span>{t`The server keeps the address ${shown}. Also reserve it in your router if you can, so that no other device gets it.`}</span></p>
{:else if step === 'open'}
  <p>{t`The server is moving to its new address. Open it there within two minutes and log in again, or the old address comes back.`}</p>
  <div class="row"><a class="btn default" href={link} target="_blank" rel="noopener">{t`Open http://${address.trim()}`}</a></div>
{:else if !main?.change}<p>{t`This connection is set up in a way that can't be changed here. You can reserve the address of the server in your router instead.`}</p>
{:else}
  <p>{t`Your router gave the server this address, and can give it another one at any time. Bookmarks and apps on your phone would stop working then. It is best to keep the address the server has now.`}</p>
  {#if step === 'undone'}<div class="row note"><Icon name="warning" /><span>{t`The new address didn't work, so the old one is back.`} {why}</span></div>{/if}
  <div class="form">
    <label for="{uid}a">{t`Address:`}</label><input id="{uid}a" type="text" bind:value={address} disabled={step === 'trying'} spellcheck="false" />
    <label for="{uid}g">{t`Router:`}</label><input id="{uid}g" type="text" bind:value={gateway} disabled={step === 'trying'} spellcheck="false" />
    <label for="{uid}d">{t`DNS servers:`}</label><input id="{uid}d" type="text" bind:value={dns} disabled={step === 'trying'} spellcheck="false" />
  </div>
  <div class="row"><button disabled={step === 'trying' || !address.trim()} onclick={save}>{step === 'trying' ? t`Trying it out...` : t`Keep this address`}</button></div>
  <p class="muted">{t`If the server can't be reached afterwards, the old settings come back by themselves after two minutes.`}</p>
{/if}

<style>
  p { margin: 0; } .ok { display: flex; gap: 10px; align-items: center; } .btn { color: var(--text); text-decoration: none; }
  .note { padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  .form input { max-width: 260px; }
</style>
