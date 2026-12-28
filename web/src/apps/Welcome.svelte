<script lang="ts">
  // Setup Wizard: looks at what a new server still needs, and only shows the steps that aren't done.
  import { untrack } from 'svelte'
  import { t, tr } from '../lib/i18n'
  import { get, post, put } from '../lib/api'
  import { shutdown } from '../lib/power'
  import { showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { quiet } from '../lib/jobs.svelte'
  import { openSettings } from '../lib/programs'
  import { poll, refreshStats, server } from '../lib/state.svelte'
  import { freeDisks } from '../lib/storage'
  import type { Basics, BasicsItem, JobView, NetworkStatus, Overview, Updates } from '../lib/types'
  import { close, open, openOnce, type AppName, type Win } from '../lib/wm.svelte'
  import Icon from '../ui/Icon.svelte'
  import type { IconName } from '../ui/icons'
  import Address from './Address.svelte'
  import Online from './Online.svelte'
  import Tailscale, { type Tailscale as TailscaleStatus } from './Tailscale.svelte'
  let { win }: { win: Win } = $props()

  type Page = 'start' | 'online' | 'basics' | 'address' | 'tailscale' | 'disks' | 'updates' | 'end'
  const order: Page[] = ['start', 'online', 'basics', 'address', 'tailscale', 'disks', 'updates', 'end']
  const pictures: Record<Page, IconName> = { start: 'wizard', online: 'ie', basics: 'settings', address: 'network', tailscale: 'share', disks: 'pool', updates: 'update', end: 'wizard' }

  let net = $state<NetworkStatus | null>(null), basics = $state<Basics | null>(null), tail = $state<TailscaleStatus | null>(null)
  let disks = $state<Overview | null>(null), updates = $state<Updates | null>(null)
  let checked = $state(false), looking = $state(false)
  let hide = $state(false)
  let page = $state<Page>('start')
  /** Steps that were shown stay in the way back, also when they are done now. */
  let seen = $state<Page[]>(['start'])
  let busy = $state(false)

  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  const online = $derived(!!net && !net.problem)
  const main = $derived(net?.links.find((l) => l.main))
  const free = $derived(disks ? freeDisks(disks) : [])
  const todo = $derived((basics?.items ?? []).filter((i) => !i.done))
  const packages = $derived(updates?.packages.length ?? 0)
  /** The package lists weren't looked at since the server started. */
  const unknown = $derived(!!updates && updates.packagesAt.startsWith('0001'))

  const wanted = $derived<Record<Page, boolean>>({
    start: true, end: true, online: !online, basics: todo.length > 0, address: !!main?.change, disks: free.length > 0,
    tailscale: online && !!tail && tail.state !== 'on', updates: online && !!updates?.command && (unknown || packages > 0),
  })
  const pages = $derived(order.filter((p) => wanted[p] || seen.includes(p)))
  const at = $derived(pages.indexOf(page))

  /** One part that can't be read doesn't keep the others from being shown. */
  const part = <T,>(path: string, set: (v: T) => void) => get<T>(path).then(set, (e) => showError(e, t`Setup Wizard`))
  const readBasics = () => part<Basics>('/basics?zone=' + encodeURIComponent(zone), (v) => (basics = v))
  const readNet = () => part<NetworkStatus>('/network', (v) => (net = v))
  const readDisks = () => part<Overview>('/disks', (v) => (disks = v))
  const readUpdates = () => part<Updates>('/updater', (v) => (updates = v))
  async function look() {
    if (looking) return
    looking = true
    await Promise.all([readBasics(), readNet(), part<TailscaleStatus>('/tailscale', (v) => (tail = v)), readDisks(), readUpdates()])
    looking = false
    checked = true
    if (online && unknown) void findUpdates()
  }
  let finding = false
  async function findUpdates() {
    if (finding) return
    finding = true
    await post('/updater/packages').catch(() => {}) // the Updater shows why it didn't work
    await readUpdates()
    finding = false
  }
  look()
  get<{ show: boolean }>('/welcome').then((w) => (hide = !w.show), () => {})
  const saveHide = () => put('/welcome', { show: !hide }).catch(showError)

  function go(step: number) {
    page = pages[at + step]!
    if (!seen.includes(page)) seen.push(page)
    if (page === 'end') {
      void look()
      // Done once is enough, unless the box is cleared again. Without internet, most of it is still to come.
      if (!hide && online) (hide = true), saveHide()
    }
  }
  $effect(() => {
    if (page === 'updates') return untrack(() => poll(readUpdates, 3000))
  })

  // --- the simple jobs
  let off = $state<string[]>([]), name = $state('')
  $effect(() => {
    if (basics && !untrack(() => name)) name = basics.host
  })
  const usable = (i: BasicsItem) => online || !i.online
  const picked = $derived(todo.filter((i) => usable(i) && !off.includes(i.id)))
  const place = zone.split('/').at(-1)!.replaceAll('_', ' ')
  function job(i: BasicsItem): [string, string] {
    switch (i.id) {
      case 'clock': return [t`Set the clock to the time in ${place}`, t`The server uses its own time zone for backups and logs. The time itself comes from the internet.`]
      case 'name': return [t`Make the server easy to find`, t`On your network you can then open http://${name || 'server'}.local instead of a number.`]
      case 'space': return [t`Use the whole system disk`, t`Linux uses only ${bytes(basics?.used ?? 0)} of it so far, and ${bytes(basics?.unused ?? 0)} are left over. Nothing is erased.`]
      case 'docker': return i.why === 'stopped' ? [t`Start Docker`, t`The apps run in Docker, but it is stopped.`]
        : i.why === 'offline' ? [t`Let Docker get updates`, t`Docker came from the USB stick. It is replaced by the normal packages. Your apps stop for a moment and are kept.`]
        : [t`Install Docker`, t`The apps from the app store run in it.`]
      case 'ssh': return [t`Allow logging in with SSH`, t`A second way into the server from another computer, in case this desktop doesn't work.`]
      case 'fixes': return [t`Install security updates automatically`, t`Every day, only for the system. Everything else stays in your hands.`]
      default: return [t`Keep the server awake`, t`It doesn't go to sleep any more, also when its lid is closed.`]
    }
  }
  async function doBasics() {
    busy = true
    try {
      if (await quiet(await post<JobView>('/basics', { items: picked.map((i) => i.id), zone, name: name.trim().toLowerCase() }))) await refreshStats().catch(() => {})
    } catch (e) {
      showError(e, t`Setup Wizard`)
    }
    await readBasics()
    busy = false
  }

  // --- what the first and the last page list
  type Line = [done: boolean, text: string]
  const short: Record<string, [string, string]> = {
    clock: [t`The clock is right`, t`Set the clock`], name: [t`The server is easy to find by its name`, t`Make the server easy to find`],
    space: [t`The whole system disk is used`, t`Use the whole system disk`], docker: [t`Docker is ready for apps`, t`Set up Docker`], ssh: [t`Logging in with SSH works`, t`Allow logging in with SSH`],
    fixes: [t`Security updates install automatically`, t`Install security updates automatically`], awake: [t`The server stays awake`, t`Keep the server awake`],
  }
  const lines = $derived<Line[]>([
    [online, online ? t`Connected to the internet` : t`Connect to the internet`],
    ...(basics?.items ?? []).map((i): Line => [i.done, short[i.id]![i.done ? 0 : 1]]),
    ...(main ? [main.change ? [false, t`Give the server a fixed address`] : [!main.dynamic, main.dynamic ? t`The address can change, and can't be fixed from here` : t`The server has a fixed address`]] as Line[] : []),
    ...(tail ? [[tail.state === 'on', tail.state === 'on' ? t`Tailscale is connected` : t`Reach the server from anywhere with Tailscale`] as Line] : []),
    ...(disks && (free.length || disks.pools.length || disks.arrays.length) ? [[!free.length, free.length ? t`Set up unused disks (${free.length})` : t`All disks are in use`] as Line] : []),
    ...(updates?.command && !unknown ? [[!packages, packages ? t`Install updates of the system (${packages})` : t`The system is up to date`] as Line] : []),
  ])
  const left = $derived(lines.filter(([done]) => !done).length)
  const more: [AppName, IconName, string][] = [
    ['browser', 'ie', t`Add apps`], ['sharing', 'share', t`Share folders with your computers`], ['backups', 'backup', t`Set up backups`], ['alerts', 'warning', t`Get alerts on your phone or by email`],
  ]
</script>

{#snippet list()}
  <div class="sunken grow list">
    {#each [...lines].sort((a, b) => Number(a[0]) - Number(b[0])) as [done, text] (text)}<div class={{ done }}><span class="mark">{#if done}<svg viewBox="0 0 7 7" shape-rendering="crispEdges"><path d="M0 2h1v1h1v1h1v-1h1v-1h1v-1h1v-1h1v3h-1v1h-1v1h-1v1h-1v1h-1v-1h-1v-1h-1z" /></svg>{:else}<i></i>{/if}</span>{text}</div>{/each}
  </div>
{/snippet}

<div class="wizard">
  <div class="art"><Icon name={pictures[page]} size={96} /></div>
  <div class="page">
    {#if page === 'start'}
      <b class="big">{t`Welcome to Stevedore95`}</b>
      <p>{t`This wizard sets up what a home server usually needs. It first looks at what is done already, and only shows the rest. You can skip every step.`}</p>
      {#if checked}
        <b>{left ? t`Still to do:` : t`Everything is set up already.`}</b>
        {@render list()}
      {:else}<div class="sunken grow list"><p>{t`Looking at the server...`}</p></div>{/if}
    {:else if page === 'online'}
      <Online {net} refresh={readNet} done={look} />
    {:else if page === 'basics'}
      <b>{t`The basics`}</b>
      {#if todo.length}
        <p>{t`Clear the box of anything you don't want. The rest is done in one go, which can take a few minutes.`}</p>
        <div class="sunken grow jobs">
          {#each todo as i (i.id)}
            {const [title, why] = $derived(job(i))}
            <label class={['check', { dim: !usable(i) }]}><input type="checkbox" checked={picked.includes(i)} disabled={busy || !usable(i)} onchange={(e) => (off = e.currentTarget.checked ? off.filter((x) => x !== i.id) : [...off, i.id])} />
              <span><b>{title}</b><br />{usable(i) ? why : t`This needs the internet.`}</span></label>
            {#if i.id === 'name' && picked.includes(i)}<div class="row name"><label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={name} disabled={busy} spellcheck="false" autocapitalize="none" maxlength="63" /></div>{/if}
          {/each}
        </div>
        <div class="row"><button disabled={busy || !picked.length} onclick={doBasics}>{busy ? t`Working...` : t`Set up`}</button></div>
      {:else}<p class="ok"><Icon name="info" size={32} /> {t`All of this is done.`}</p>{/if}
    {:else if page === 'address'}
      <Address {net} refresh={readNet} />
    {:else if page === 'tailscale'}
      <b>{t`Reach the server from anywhere`}</b>
      <Tailscale changed={(now) => (tail = now)} />
    {:else if page === 'disks'}
      <b>{t`Disks`}</b>
      {#if free.length}
        <p>{t`These disks aren't used yet:`}</p>
        <div class="sunken grow list">{#each free as d (d.path)}<div><Icon name="disk" /> <b>{d.name}</b> {d.model}, {bytes(d.size)}</div>{/each}</div>
        <p>{t`The Storage Setup Wizard suggests a layout for them, and says what would be erased. If a disk has files you want to keep, open My Computer and mount it there instead.`}</p>
        <div class="row"><button onclick={() => open('setup', { done: readDisks })}>{t`Storage Setup Wizard...`}</button><button onclick={() => open('explorer')}>{t`My Computer`}</button><button onclick={readDisks}>{t`Look again`}</button></div>
      {:else}<p class="ok"><Icon name="info" size={32} /> {t`All disks are in use.`}</p>{/if}
    {:else if page === 'updates'}
      <b>{t`Updates of the system`}</b>
      {#if unknown}<p>{t`Looking for updates...`}</p>
      {:else if updates?.upgrading}<p>{t`The updates are being installed.`}</p>
      {:else if packages}
        <p>{t`Packages with a newer version: ${packages}. The Updater installs them in a terminal window, and may ask you to confirm. You can go on while it works.`}</p>
      {:else}<p class="ok"><Icon name="info" size={32} /> {t`The system is up to date.`}</p>{/if}
      <div class="row"><button onclick={() => openOnce('updater')}>{t`Open Updater`}</button></div>
    {:else}
      <b class="big">{left ? t`Your server is ready to use` : t`Your server is set up`}</b>
      {#if left}<p>{t`You left some things out. Open Setup Wizard in the Start menu if you want to do them later.`}</p>{/if}
      {#if updates?.reboot}<div class="row note"><Icon name="warning" /><span class="grow">{t`Restart the server to finish installing the updates.`}</span><button onclick={shutdown}>{t`Restart...`}</button></div>{/if}
      {@render list()}
      <b>{t`What to do next:`}</b>
      <div class="more">{#each more as [app, icon, text] (app)}<button onclick={() => openOnce(app)}><Icon name={icon} /> {text}</button>{/each}<button onclick={() => openSettings(t`Accounts`)}><Icon name="user" /> {t`Add people`}</button></div>
    {/if}
  </div>
</div>
<div class="row foot">
  <label class="check grow"><input type="checkbox" bind:checked={hide} onchange={saveHide} />{t`Don't show this wizard again`}</label>
  <button disabled={at === 0 || busy} onclick={() => go(-1)}>{t`< Back`}</button>
  {#if page === 'end'}<button class="default" onclick={() => close(win)}>{t`Finish`}</button>
  {:else}<button class="default" disabled={!checked || busy} onclick={() => go(1)}>{wanted[page] && page !== 'start' ? t`Skip >` : t`Next >`}</button>{/if}
  {#if page !== 'end'}<button onclick={() => close(win)}>{t`Cancel`}</button>{/if}
</div>

<style>
  .wizard { flex: 1; min-height: 0; display: flex; gap: 14px; padding: 12px; }
  .art { width: 120px; flex: none; background: var(--art); box-shadow: var(--sunken); display: grid; place-items: center; }
  .page { flex: 1; min-width: 0; overflow: auto; display: flex; flex-direction: column; gap: 8px; } .page > :global(p) { margin: 0; }
  .page > :global(*) { flex-shrink: 0; } .page > .grow { flex: 1 0 90px; min-height: 90px; }
  .big { font-size: 1.35em; }
  .list, .jobs { overflow: auto; padding: 6px; } .list > div { display: flex; gap: 6px; align-items: center; margin-bottom: 4px; } .list p { margin: 0; }
  .done { color: var(--muted); } .mark { flex: none; width: 13px; height: 13px; display: grid; place-items: center; } .mark svg { width: 7px; height: 7px; fill: #008000; } .mark i { width: 5px; height: 5px; background: var(--title); }
  .jobs > label { align-items: flex-start; margin-bottom: 7px; } .dim { color: var(--muted); } .name { margin: -2px 0 8px 19px; } .name input { width: 180px; }
  .ok { display: flex; gap: 10px; align-items: center; }
  .note { padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); }
  .more { display: flex; flex-wrap: wrap; gap: 6px; }
  .foot { padding: 0 12px 12px; } .foot .check { min-width: 0; }
  :global(.w480) .art { display: none; }
</style>
