<script lang="ts">
  // Brings a server to the internet that was installed without it.
  import { t } from '../lib/i18n'
  import { post } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { quiet } from '../lib/jobs.svelte'
  import type { JobView, NetworkLink, NetworkStatus, WifiNetwork } from '../lib/types'
  import Icon from '../ui/Icon.svelte'
  let { net, refresh, done }: { net: NetworkStatus | null; refresh: () => Promise<unknown>; done: () => Promise<unknown> } = $props()
  const uid = $props.id()

  let busy = $state(false), found = $state<WifiNetwork[] | null>(null)
  let ssid = $state(''), password = $state('')
  const wifi = $derived(net?.links.find((l) => l.wifi))
  /** Cards that could get an address from the router. */
  const idle = $derived(net?.links.filter((l) => !l.wifi && !l.address) ?? [])
  const secure = $derived(found?.find((w) => w.name === ssid)?.secure ?? true)
  const problems: Record<string, string> = {
    cable: t`No network is connected. Plug a network cable into the server, or choose a Wi-Fi network.`,
    address: t`A cable is connected, but the server has no address from your router.`,
    internet: t`The server is connected to your network, but the internet can't be reached. Check that your router is online.`,
    dns: t`The internet can be reached, but names such as github.com aren't found. Restart your router, or check its DNS settings.`,
  }
  const about = (l: NetworkLink) => (l.address ? l.address : l.connected ? t`connected, without an address` : l.wifi ? t`Wi-Fi, not connected` : t`no cable, or not set up`)

  async function again() {
    busy = true
    await refresh()
    if (!net?.problem) await done()
    busy = false
  }
  async function run(op: string, body: object) {
    busy = true
    try {
      await quiet(await post<JobView>('/network/' + op, body))
    } catch (e) {
      showError(e, t`Network`)
    }
    await again()
  }
  async function scan() {
    busy = true
    try {
      found = await post<WifiNetwork[]>('/network/scan', { link: wifi!.name })
      if (!ssid && found.length) ssid = found[0]!.name
    } catch (e) {
      showError(e, t`Wi-Fi`)
      found ??= []
    }
    busy = false
  }
  $effect(() => {
    if (net?.problem && wifi && net.wifi === 'ready' && !found && !busy) void scan()
  })
</script>

<b>{t`Connect to the internet`}</b>
{#if net && !net.problem}<p class="ok"><Icon name="info" size={32} /> {t`The server is connected to the internet.`}</p>
{:else if net}
  <p>{problems[net.problem ?? ''] ?? ''}</p>
  <div class="form selectable">{#each net.links as l (l.name)}<span>{l.name}:</span><span class="row">{about(l)}{#if idle.includes(l)}<button disabled={busy} onclick={() => run('connect', { link: l.name })}>{t`Connect`}</button>{/if}</span>{/each}</div>
  {#if wifi && net.wifi === 'ready'}
    <fieldset disabled={busy}><legend>{t`Wi-Fi`}</legend>
      <div class="form">
        <label for="{uid}w">{t`Network:`}</label>
        {#if found?.length}<div class="row"><select id="{uid}w" class="grow" bind:value={ssid}>{#each found as w (w.name)}<option value={w.name}>{w.name} ({w.signal}%)</option>{/each}</select><button onclick={scan}>{t`Look again`}</button></div>
        {:else}<input id="{uid}w" type="text" bind:value={ssid} placeholder={found ? t`Type its name` : t`Looking for networks...`} spellcheck="false" autocapitalize="none" />{/if}
        {#if secure}<label for="{uid}p">{t`Password:`}</label><input id="{uid}p" type="password" bind:value={password} autocomplete="off" />{/if}
      </div>
      <div class="row join"><button disabled={!ssid || busy} onclick={() => run('join', { link: wifi.name, ssid, password: secure ? password : '' })}>{busy ? t`Working...` : t`Connect`}</button></div>
    </fieldset>
  {:else if wifi}<p class="muted">{t`Wi-Fi needs the package wpasupplicant, which is missing. Connect a cable first, then install it in a terminal.`}</p>{/if}
  <div class="row"><button disabled={busy} onclick={again}>{t`Check again`}</button></div>
{/if}

<style>
  p { margin: 0; } .ok { display: flex; gap: 10px; align-items: center; } .join { margin-top: 8px; } select { min-width: 0; }
</style>
