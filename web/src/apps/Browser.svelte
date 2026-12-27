<script lang="ts">
  // "Internet Explorer": the app store, dressed as a website from 1998.
  import { get, post } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { password } from '../lib/format'
  import { follow } from '../lib/jobs.svelte'
  import { server } from '../lib/state.svelte'
  import type { JobView, StoreApp } from '../lib/types'
  import { editStack } from '../lib/actions'
  import type { Win } from '../lib/wm.svelte'
  import AppIcon from '../ui/AppIcon.svelte'
  import Icon from '../ui/Icon.svelte'

  const SITE = 'http://www.appdepot.stevedore95/'
  let { win }: { win: Win } = $props()
  let page = $state('') // '', 'category/<name>', 'app/<id>', 'search/<text>', 'custom'
  let address = $state(SITE)
  let past = $state<string[]>([])
  let future = $state<string[]>([])
  let apps = $state<StoreApp[]>([])
  let loading = $state(true)
  let error = $state('')
  let view = $state<HTMLElement>()

  let form = $state({ name: '', values: {} as Record<string, string> })
  let custom = $state({ name: '', compose: 'services:\n  myapp:\n    image: \n    restart: unless-stopped\n    ports:\n      - "8080:80"\n    volumes:\n      - ./data:/data\n', env: '' })
  let busy = $state(false)
  let query = $state('')

  async function load() {
    loading = true
    error = ''
    try {
      apps = await get<StoreApp[]>('/catalog')
    } catch (e) {
      error = (e as Error).message
    }
    loading = false
  }
  load()

  const [kind, arg] = $derived.by(() => {
    const i = page.indexOf('/')
    return i < 0 ? [page, ''] : [page.slice(0, i), decodeURIComponent(page.slice(i + 1))]
  })
  const categories = $derived([...new Set(apps.map((a) => a.category))].sort())
  const app = $derived(kind === 'app' ? apps.find((a) => a.id === arg) : undefined)
  const found = $derived.by(() => {
    if (kind === 'category') return apps.filter((a) => a.category === arg)
    const words = arg.toLowerCase().split(/\s+/)
    return apps.filter((a) => words.every((w) => `${a.title} ${a.tagline} ${a.description} ${a.category}`.toLowerCase().includes(w)))
  })
  const installed = (id: string) => server.stacks.some((s) => s.name === id)
  /** A different pick each day, like a hand-updated home page. */
  const pick = $derived(apps[Math.floor(Date.now() / 86_400_000) % (apps.length || 1)])

  $effect(() => {
    win.title = `${app?.title ?? (kind === 'custom' ? 'Submit an app' : (arg || 'The App Depot'))} - Internet Explorer`
  })
  $effect(() => {
    if (!app) return
    form = { name: app.id, values: Object.fromEntries(app.inputs.map((i) => [i.key, i.type === 'password' ? password() : i.default])) }
  })

  function show(to: string) {
    page = to
    address = SITE + to
    view?.scrollTo(0, 0)
  }
  function go(to: string) {
    if (to === page) return
    past = [...past, page]
    future = []
    show(to)
  }
  function step(back: boolean) {
    const to = (back ? past : future).at(-1)
    if (to === undefined) return
    if (back) ((past = past.slice(0, -1)), (future = [...future, page]))
    else ((future = future.slice(0, -1)), (past = [...past, page]))
    show(to)
  }
  function navigate(e: SubmitEvent) {
    e.preventDefault()
    const a = address.trim()
    if (a.startsWith(SITE)) return go(a.slice(SITE.length))
    if (/^(https?:\/\/)?[\w-]+(\.[\w-]+)+(:\d+)?(\/\S*)?$/.test(a)) {
      window.open(/^https?:/.test(a) ? a : 'http://' + a, '_blank', 'noopener') // real sites get a real tab
      address = SITE + page
    } else go('search/' + encodeURIComponent(a))
  }
  function search(e: SubmitEvent) {
    e.preventDefault()
    if (query.trim()) go('search/' + encodeURIComponent(query.trim()))
  }

  async function install(e: SubmitEvent, path: string, body: object) {
    e.preventDefault()
    busy = true
    try {
      await follow(await post<JobView>(path, body))
    } catch (err) {
      showError(err, 'Install')
    }
    busy = false
  }
</script>

{#snippet link(to: string, text: string)}<a href={SITE + to} onclick={(e) => (e.preventDefault(), go(to))}>{text}</a>{/snippet}
{#snippet row(a: StoreApp)}
  <tr><td class="ico"><AppIcon src={a.icon} /></td><td><b>{@render link('app/' + a.id, a.title)}</b>{#if installed(a.id)} <span class="got">INSTALLED</span>{/if}<br />{a.description}</td></tr>
{/snippet}

<div class="toolbar">
  <button class="tool" disabled={!past.length} onclick={() => step(true)}>Back</button>
  <button class="tool" disabled={!future.length} onclick={() => step(false)}>Forward</button>
  <button class="tool" onclick={load}>Refresh</button>
  <button class="tool" onclick={() => go('')}>Home</button>
  <span class="grow"></span><span class={['throb', { busy: loading || busy }]}><Icon name="ie" size={32} /></span>
</div>
<form class="row address" onsubmit={navigate}><label for="ad{win.id}">Address</label><input id="ad{win.id}" class="grow" type="text" bind:value={address} spellcheck="false" /><button style="min-width: 40px">Go</button></form>

<div class="sunken web selectable" bind:this={view}>
  {#if error}
    <div class="plain"><h2>The page cannot be displayed</h2><p>{error}</p><p>Press Refresh to try again.</p></div>
  {:else if !loading || apps.length}
    <div class="site">
      <header><h1>The App Depot</h1><p>Your one-stop shop for software on the Information Superhighway!</p></header>
      <div class="ticker"><span>*** Welcome to The App Depot! *** {apps.length} apps in stock *** Every one runs on YOUR server *** No shareware! No trial periods! *** Tell your friends! ***</span></div>
      <div class="cols">
        <nav>
          <div class="cap">Departments</div>
          <ul>
            <li>{@render link('', 'Home page')}</li>
            {#each categories as c (c)}<li>{@render link('category/' + encodeURIComponent(c), c)}</li>{/each}
          </ul>
          <div class="cap">Search</div>
          <form onsubmit={search}><input type="text" bind:value={query} aria-label="Search apps" /><button>Find it!</button></form>
          <div class="cap">Webmasters</div>
          <ul><li>{@render link('custom', 'Add your own compose file')}</li></ul>
          <p class="best">Best viewed in<br /><b>800 x 600</b><br />with 256 colours</p>
        </nav>
        <main>
          {#if kind === ''}
            {#if pick}
              <div class="pick"><div class="burst">COOL APP<br />OF THE DAY</div><AppIcon src={pick.icon} size={64} /><div><h2>{@render link('app/' + pick.id, pick.title)}</h2><i>"{pick.tagline}"</i><p>{pick.description}</p></div></div>
            {/if}
            <hr class="rainbow" />
            <h2>All apps, A to Z</h2>
            {#each categories as c (c)}
              <h3>{c}</h3>
              <p class="az">{#each apps.filter((a) => a.category === c) as a, i (a.id)}{i ? ' | ' : ''}<span class="nb"><AppIcon src={a.icon} size={16} /> {@render link('app/' + a.id, a.title)}</span>{/each}</p>
            {/each}
          {:else if app}
            <table class="hero"><tbody><tr><td><AppIcon src={app.icon} size={64} /></td><td><h2>{app.title}</h2><i>"{app.tagline}"</i></td></tr></tbody></table>
            <p>{app.description}</p>
            <p>Official site: <a href={app.website} target="_blank" rel="noopener noreferrer">{app.website}</a></p>
            {#if app.notes}<div class="noteb"><b>Good to know:</b> {app.notes}</div>{/if}
            {#if installed(form.name)}<p class="got2">You already have an app called {form.name}. To install a second copy, choose another name and another port.</p>{/if}
            <form class="order" onsubmit={(e) => install(e, '/catalog/' + app.id, form)}>
              <div class="cap">Order form</div>
              <div class="fields">
                <label for="nm{win.id}">Name:</label><input id="nm{win.id}" type="text" bind:value={form.name} pattern="[a-z0-9][a-z0-9_\-]*" title="Lowercase letters, numbers, - and _" required />
                {#each app.inputs as i (i.key)}
                  <label for="{i.key}{win.id}">{i.label}:</label>
                  <div><input id="{i.key}{win.id}" type="text" inputmode={i.type === 'port' ? 'numeric' : 'text'} bind:value={form.values[i.key]} required spellcheck="false" autocomplete="off" />
                    {#if i.type === 'password'}<small>A random one was made for you. Write it down!</small>{:else if i.help}<small>{i.help}</small>{/if}</div>
                {/each}
              </div>
              <button class="buy" disabled={busy}>{busy ? 'Installing...' : 'INSTALL NOW!'}</button> <b class="free">Only $0.00!</b>
            </form>
            <details><summary>View source (compose file)</summary><pre>{app.compose}</pre></details>
          {:else if kind === 'custom'}
            <h2>Add your own compose file</h2>
            <p>Paste any <tt>docker compose</tt> file. It is checked by Docker, saved in its own folder in <tt>{server.settings?.stacksDir}</tt>, and started.</p>
            <form class="order" onsubmit={(e) => install(e, '/stacks', custom)}>
              <div class="cap">Submission form</div>
              <div class="fields"><label for="cn{win.id}">Name:</label><input id="cn{win.id}" type="text" bind:value={custom.name} pattern="[a-z0-9][a-z0-9_\-]*" title="Lowercase letters, numbers, - and _" required /></div>
              <label for="cc{win.id}">Compose file:</label><textarea id="cc{win.id}" rows="14" bind:value={custom.compose} spellcheck="false" wrap="off"></textarea>
              <label for="ce{win.id}">.env file (optional):</label><textarea id="ce{win.id}" rows="4" bind:value={custom.env} spellcheck="false" wrap="off"></textarea>
              <button class="buy" disabled={busy}>{busy ? 'Installing...' : 'SUBMIT!'}</button>
            </form>
            {#if server.stacks.some((s) => s.name === custom.name)}<p>{custom.name} exists. <button onclick={() => editStack(custom.name)}>Edit it</button></p>{/if}
          {:else if kind === 'category' || kind === 'search'}
            <h2>{kind === 'search' ? `Results for "${arg}"` : arg}</h2>
            {#if found.length}<table class="results"><tbody>{#each found as a (a.id)}{@render row(a)}{/each}</tbody></table>
            {:else}<p>Sorry, no matches! Try another word, or {@render link('custom', 'add your own compose file')}.</p>{/if}
          {:else}<h2>404 Not Found</h2><p>That page has moved to a new GeoCity. Try the {@render link('', 'home page')}.</p>{/if}
        </main>
      </div>
      <footer><hr class="rainbow" />[ {@render link('', 'Home')} | {@render link('custom', 'Add your own')} ]<br />You are visitor number <span class="counter">{String(95000 + server.containers.length).padStart(7, '0')}</span><br /><small>This page is always under construction.</small></footer>
    </div>
  {/if}
</div>
<div class="status"><span class="grow">{loading ? 'Opening page...' : 'Done'}</span><span>Local server zone</span></div>

<style>
  .address { padding: 2px 6px 4px; }
  .throb { background: #000; padding: 2px; line-height: 0; box-shadow: var(--thin); } .throb.busy :global(svg) { animation: spin 1.2s steps(8) infinite; }
  @keyframes spin { to { rotate: 360deg; } }
  .web { flex: 1; min-height: 0; overflow: auto; padding: 2px; font: 15px/1.35 'Times New Roman', Times, serif; }
  .plain { padding: 20px; }
  .site { min-height: 100%; padding: 12px; background-color: #000033; background-image: radial-gradient(#fff 1px, transparent 1.4px), radial-gradient(#99f 1px, transparent 1.4px), radial-gradient(#ffc 1px, transparent 1.2px); background-size: 97px 89px, 61px 71px, 131px 113px; background-position: 10px 20px, 40px 50px, 80px 5px; }
  header { text-align: center; color: #ffff66; } header p { margin: 0 0 8px; color: #66ffff; font-style: italic; }
  h1 { margin: 0; font: 700 38px/1.1 'Comic Sans MS', 'Comic Neue', 'Times New Roman', cursive; text-shadow: 2px 2px #ff0066, 4px 4px #000; }
  h2 { margin: 0 0 6px; font-size: 22px; color: #990000; } h3 { margin: 10px 0 2px; font-size: 16px; color: #006600; }
  .ticker { overflow: hidden; background: #000; color: #00ff00; border: 2px ridge #c0c0c0; font: 13px 'Courier New', monospace; padding: 2px 0; margin-bottom: 10px; }
  .ticker span { display: inline-block; white-space: nowrap; padding-left: 100%; animation: ticker 32s linear infinite; } @keyframes ticker { to { transform: translateX(-100%); } }
  .cols { display: flex; gap: 10px; align-items: flex-start; }
  nav { width: 160px; flex: none; background: #ffffcc; border: 4px outset #cccc99; padding: 6px; font-size: 14px; }
  .cap { background: #000080; color: #fff; font: 700 13px Arial, sans-serif; padding: 2px 6px; margin-bottom: 4px; }
  ul { margin: 0 0 10px; padding-left: 18px; } nav form { display: flex; flex-direction: column; gap: 4px; margin-bottom: 10px; } nav input { width: 100%; }
  .best { text-align: center; font-size: 12px; border: 2px dashed #990000; padding: 4px; margin: 0; }
  main { flex: 1; min-width: 0; background: #fff; border: 4px outset #c0c0c0; padding: 12px; }
  .pick { display: flex; flex-wrap: wrap; gap: 14px; align-items: center; background: #ffff99; border: 3px double #ff6600; padding: 12px; } .pick > div:last-child { flex: 1; min-width: 180px; } .pick p { margin: 6px 0 0; }
  .burst { background: #ff0000; color: #ffff00; font: 700 13px/1.2 Arial, sans-serif; padding: 8px; text-align: center; rotate: -8deg; border: 2px solid #ffff00; outline: 2px solid #ff0000; }
  .rainbow { height: 5px; margin: 12px 0; border: 0; background: linear-gradient(90deg, red, orange, yellow, lime, cyan, blue, magenta); }
  .az { margin: 0; line-height: 1.7; } .nb { white-space: nowrap; }
  .results td { padding: 8px; vertical-align: top; border-bottom: 1px solid #c0c0c0; } .ico { width: 48px; }
  .hero td { padding-right: 14px; } .got { background: #006600; color: #fff; font: 700 10px Arial, sans-serif; padding: 1px 4px; } .got2 { color: #006600; font-weight: 700; }
  .noteb { background: #ffffcc; border: 1px solid #999900; padding: 8px; margin-bottom: 10px; }
  .order { background: #e8e8e8; border: 3px ridge #c0c0c0; padding: 8px; margin-bottom: 12px; }
  .fields { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 8px 12px; align-items: baseline; padding: 6px; } .fields input { width: 100%; max-width: 340px; } .fields small { display: block; color: #505050; }
  .order textarea { width: 100%; margin: 2px 0 8px; }
  .buy { font: 700 15px Arial, sans-serif; color: #fff; background: #ff6600; padding: 6px 16px; margin: 4px 6px; } .free { color: #cc0000; font-size: 18px; }
  pre { overflow: auto; background: #000; color: #00ff00; padding: 8px; font: 12px 'Courier New', monospace; } summary { color: #0000ff; }
  footer { text-align: center; color: #fff; padding-top: 6px; } footer a { color: #66ffff; } .counter { background: #000; color: #ff3300; font: 700 16px 'Courier New', monospace; letter-spacing: 3px; padding: 1px 4px; border: 2px inset #808080; }
  :global(.w620) .cols { flex-direction: column; } :global(.w620) nav { width: 100%; } :global(.w620) main { width: 100%; }
  @media (prefers-reduced-motion: reduce) { .ticker span { animation: none; padding-left: 6px; } .throb.busy :global(svg) { animation: none; } }
</style>
