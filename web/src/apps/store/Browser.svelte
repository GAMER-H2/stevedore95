<script lang="ts">
  // "Internet Explorer": the app store, dressed as a website from 1998.
  import { t, tr } from '../../lib/i18n'
  import Rich, { SLOT } from '../../ui/Rich.svelte'
  import { tick } from 'svelte'
  import { get, post, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { password } from '../../lib/format'
  import { follow } from '../../lib/jobs.svelte'
  import { server } from '../../lib/state.svelte'
  import type { JobView, StoreApp } from '../../lib/types'
  import { editStack } from '../../lib/actions'
  import { scrollBack } from '../../lib/scroll'
  import type { Win } from '../../lib/windows/wm.svelte'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Icon from '../../ui/Icon.svelte'
  import Step from '../../ui/Step.svelte'
  import HubImage from './HubImage.svelte'
  import HubList from './HubList.svelte'

  const SITE = 'http://www.appdepot.stevedore95/'
  /** A page and how far it was scrolled. */
  type Place = [page: string, top: number]
  let { win, page: first = '', own }: { win: Win; page?: string; /** What was typed for an app of one's own. */ own?: Record<'name' | 'compose' | 'env', string> } = $props()
  // svelte-ignore state_referenced_locally
  let page = $state(first) // '', 'category/<name>', 'app/<id>', 'search/<text>', 'custom', 'hub/<image>', 'by/<publisher>'
  // svelte-ignore state_referenced_locally
  let address = $state(SITE + first)
  let past = $state<Place[]>([])
  let future = $state<Place[]>([])
  let apps = $state<StoreApp[]>([])
  let loading = $state(true)
  let error = $state('')
  let view = $state<HTMLElement>()

  let form = $state({ name: '', values: {} as Record<string, string> })
  // svelte-ignore state_referenced_locally
  let custom = $state(own ?? { name: '', compose: 'services:\n  myapp:\n    image: \n    restart: unless-stopped\n    ports:\n      - "8080:80"\n    volumes:\n      - ./data:/data\n', env: '' })
  let busy = $state(false)
  let query = $state('')

  async function load() {
    loading = true
    error = ''
    try {
      apps = (await get<StoreApp[]>('/catalog')).map((a) => ({
        ...a, category: tr(a.category), tagline: tr(a.tagline), description: tr(a.description), notes: a.notes && tr(a.notes),
        inputs: a.inputs.map((i) => ({ ...i, label: tr(i.label), help: i.help && tr(i.help) })),
      }))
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
    win.title = `${app?.title ?? (kind === 'custom' ? t`Submit an app` : arg || 'The App Depot')} - Internet Explorer`
  })
  $effect(() => {
    if (!app) return
    form = { name: app.id, values: Object.fromEntries(app.inputs.map((i) => [i.key, i.type === 'password' ? password() : i.default])) }
  })

  function show(to: string, top = 0) {
    page = to
    address = SITE + to
    tick().then(() => view && scrollBack(view, top))
  }
  const here = (): Place => [page, view?.scrollTop ?? 0]
  function go(to: string) {
    if (to === page) return
    past = [...past, here()]
    future = []
    show(to)
  }
  function step(back: boolean) {
    const to = (back ? past : future).at(-1)
    if (to === undefined) return
    if (back) ((past = past.slice(0, -1)), (future = [...future, here()]))
    else ((future = future.slice(0, -1)), (past = [...past, here()]))
    show(...to)
  }
  // svelte-ignore state_referenced_locally
  Object.assign(win, { nav: step, keep: () => ({ page, own: custom }) })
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
      showError(err, t`Install`)
    }
    busy = false
  }
</script>

{#snippet link(to: string, text: string)}<a href={SITE + to} onclick={(e) => (e.preventDefault(), go(to))}>{text}</a>{/snippet}
{#snippet row(a: StoreApp)}
  <tr><td class="ico"><AppIcon src={a.icon} /></td><td><b>{@render link('app/' + a.id, a.title)}</b>{#if installed(a.id)} <span class="got">{t`INSTALLED`}</span>{/if}<br />{a.description}</td></tr>
{/snippet}

<div class="toolbar">
  <Step back={!!past.length} forward={!!future.length} go={step} />
  <button class="tool" onclick={load}>{t`Refresh`}</button>
  <button class="tool" onclick={() => go('')}>{t`Home`}</button>
  <span class="grow"></span><span class={['throb', { busy: loading || busy }]}><Icon name="ie" size={32} /></span>
</div>
<form class="row address" onsubmit={navigate}><label for="ad{win.id}">{t`Address`}</label><input id="ad{win.id}" class="grow" type="text" bind:value={address} spellcheck="false" /><button style="min-width: 40px">{t`Go`}</button></form>

<div class="sunken web selectable" bind:this={view}>
  {#if error}
    <div class="plain"><h2>{t`The page cannot be displayed`}</h2><p>{error}</p><p>{t`Press Refresh to try again.`}</p></div>
  {:else if !loading || apps.length}
    <div class="site">
      <header><h1>{'The App Depot'}</h1><p>{t`Your one-stop shop for software on the Information Superhighway!`}</p></header>
      <div class="ticker"><span>{t`*** Welcome to The App Depot! *** ${apps.length} apps in stock *** Every one runs on YOUR server *** No shareware! No trial periods! *** Tell your friends! ***`}</span></div>
      <div class={['cols', { inner: page !== '' }]}>
        <nav>
          <div class="cap">{t`Departments`}</div>
          <ul>
            <li>{@render link('', t`Home page`)}</li>
            {#each categories as c (c)}<li>{@render link('category/' + encodeURIComponent(c), c)}</li>{/each}
          </ul>
          <div class="cap">{t`Search`}</div>
          <form onsubmit={search}><input type="text" bind:value={query} aria-label={t`Search apps`} /><button>{t`Find it!`}</button></form>
          <div class="cap">{'Docker Hub'}</div>
          <ul><li>{@render link('by/library', t`Official images`)}</li><li>{@render link('by/linuxserver', 'LinuxServer.io')}</li></ul>
          <div class="cap">{t`Webmasters`}</div>
          <ul><li>{@render link('custom', t`Add your own compose file`)}</li></ul>
          <p class="best">{t`Best viewed in`}<br /><b>800 x 600</b><br />{t`with 256 colours`}</p>
        </nav>
        <main>
          {#if kind === ''}
            {#if pick}
              <div class="pick"><div class="burst">{t`COOL APP`}<br />{t`OF THE DAY`}</div><AppIcon src={pick.icon} size={64} /><div><h2>{@render link('app/' + pick.id, pick.title)}</h2><i>"{pick.tagline}"</i><p>{pick.description}</p></div></div>
            {/if}
            <p class="new"><b class="free">{t`NEW!`}</b> {t`The search finds everything on Docker Hub too.`}</p>
            <hr class="rainbow" />
            <h2>{t`All apps, A to Z`}</h2>
            {#each categories as c (c)}
              <h3>{c}</h3>
              <p class="az">{#each apps.filter((a) => a.category === c) as a, i (a.id)}{i ? ' | ' : ''}<span class="nb"><AppIcon src={a.icon} size={16} /> {@render link('app/' + a.id, a.title)}</span>{/each}</p>
            {/each}
          {:else if app}
            <table class="hero"><tbody><tr><td><AppIcon src={app.icon} size={64} /></td><td><h2>{app.title}</h2><i>"{app.tagline}"</i></td></tr></tbody></table>
            <p>{app.description}</p>
            <p>{t`Official site:`} <a href={app.website} target="_blank" rel="noopener noreferrer">{app.website}</a></p>
            {#if app.notes}<div class="noteb"><b>{t`Good to know:`}</b> {app.notes}</div>{/if}
            {#if installed(form.name)}<p class="got2">{t`You already have an app called ${form.name}. To install a second copy, choose another name and another port.`}</p>{/if}
            <form class="order" onsubmit={(e) => install(e, '/catalog/' + app.id, form)}>
              <div class="cap">{t`Order form`}</div>
              <div class="fields">
                <label for="nm{win.id}">{t`Name:`}</label><input id="nm{win.id}" type="text" bind:value={form.name} pattern="[a-z0-9][a-z0-9_\-]*" title={t`Lowercase letters, numbers, - and _`} required />
                {#each app.inputs as i (i.key)}
                  <label for="{i.key}{win.id}">{i.label}:</label>
                  <div><input id="{i.key}{win.id}" type="text" inputmode={i.type === 'port' ? 'numeric' : 'text'} bind:value={form.values[i.key]} required spellcheck="false" autocomplete="off" />
                    {#if i.type === 'password'}<small>{t`A random one was made for you. Write it down!`}</small>{:else if i.help}<small>{i.help}</small>{/if}</div>
                {/each}
              </div>
              <button class="buy" disabled={busy}>{busy ? t`Installing...` : t`INSTALL NOW!`}</button> <b class="free">{t`Only $0.00!`}</b>
            </form>
            <details><summary>{t`View source (compose file)`}</summary><pre>{app.compose}</pre></details>
          {:else if kind === 'custom'}
            <h2>{t`Add your own compose file`}</h2>
            <p>{t`Paste any`} <tt>{t`docker compose`}</tt> {t`file. It is checked by Docker, saved in its own folder in`} <tt>{server.settings?.stacksDir}</tt>{t`, and started.`}</p>
            <form class="order" onsubmit={(e) => install(e, '/stacks', custom)}>
              <div class="cap">{t`Submission form`}</div>
              <div class="fields"><label for="cn{win.id}">{t`Name:`}</label><input id="cn{win.id}" type="text" bind:value={custom.name} pattern="[a-z0-9][a-z0-9_\-]*" title={t`Lowercase letters, numbers, - and _`} required /></div>
              <label for="cc{win.id}">{t`Compose file:`}</label><textarea id="cc{win.id}" rows="14" bind:value={custom.compose} spellcheck="false" wrap="off"></textarea>
              <label for="ce{win.id}">{t`.env file (optional):`}</label><textarea id="ce{win.id}" rows="4" bind:value={custom.env} spellcheck="false" wrap="off"></textarea>
              <button class="buy" disabled={busy}>{busy ? t`Installing...` : t`SUBMIT!`}</button>
            </form>
            {#if server.stacks.some((s) => s.name === custom.name)}<p>{t`${custom.name} exists.`} <button onclick={() => editStack(custom.name)}>{t`Edit it`}</button></p>{/if}
          {:else if kind === 'hub'}
            {#key arg}<HubImage id={win.id} name={arg} {busy} {link} {install} example={(name, compose) => ((custom = { name, compose, env: '' }), go('custom'))} />{/key}
          {:else if kind === 'by'}
            <h2>{arg === 'library' ? t`Official images` : arg}</h2>
            {#key arg}<HubList from={'/hub/by?who=' + q(arg)} {link} />{/key}
          {:else if kind === 'category' || kind === 'search'}
            <h2>{kind === 'search' ? t`Results for "${arg}"` : arg}</h2>
            {#if found.length}<table class="results"><tbody>{#each found as a (a.id)}{@render row(a)}{/each}</tbody></table>
            {:else}<p><Rich text={t`Sorry, no matches! Try another word, or ${SLOT}.`}>{@render link('custom', t`add your own compose file`)}</Rich></p>{/if}
            {#if kind === 'search' && arg}<hr class="rainbow" /><h2>{t`On Docker Hub`}</h2>{#key arg}<HubList from={'/hub/search?q=' + q(arg)} {link} />{/key}{/if}
          {:else}<h2>{t`404 Not Found`}</h2><p><Rich text={t`That page has moved to a new GeoCity. Try the ${SLOT}.`}>{@render link('', t`home page`)}</Rich></p>{/if}
        </main>
      </div>
      <footer><hr class="rainbow" />[ {@render link('', t`Home`)} | {@render link('custom', t`Add your own`)} ]<br />{t`You are visitor number`} <span class="counter">{String(95000 + server.containers.length).padStart(7, '0')}</span><br /><small>{t`This page is always under construction.`}</small></footer>
    </div>
  {/if}
</div>
<div class="status"><span class="grow">{loading ? t`Opening page...` : t`Done`}</span><span>{t`Local server zone`}</span></div>

<style>
  .address { padding: 2px 6px 4px; }
  .throb { background: #000; padding: 2px; line-height: 0; box-shadow: var(--thin); } .throb.busy :global(svg) { animation: spin 1.2s steps(8) infinite; }
  @keyframes spin { to { rotate: 360deg; } }
  .web { flex: 1; min-height: 0; overflow: auto; padding: 2px; font: 15px/1.35 var(--web,) 'Times New Roman', Times, serif; }
  .plain { padding: 20px; }
  .site { min-height: 100%; padding: 12px; background-color: #000033; background-image: radial-gradient(#fff 1px, transparent 1.4px), radial-gradient(#99f 1px, transparent 1.4px), radial-gradient(#ffc 1px, transparent 1.2px); background-size: 97px 89px, 61px 71px, 131px 113px; background-position: 10px 20px, 40px 50px, 80px 5px; }
  header { text-align: center; color: #ffff66; } header p { margin: 0 0 8px; color: #66ffff; font-style: italic; }
  h1 { margin: 0; font: 700 38px/1.1 var(--web,) 'Comic Sans MS', 'Comic Neue', 'Times New Roman', cursive; text-shadow: 2px 2px #ff0066, 4px 4px #000; }
  .site :global(h2) { margin: 0 0 6px; font-size: 22px; color: #990000; } .site :global(h3) { margin: 10px 0 2px; font-size: 16px; color: #006600; }
  .ticker { overflow: hidden; background: #000; color: #00ff00; border: 2px ridge #c0c0c0; font: 13px var(--web,) 'Courier New', monospace; padding: 2px 0; margin-bottom: 10px; }
  .ticker span { display: inline-block; white-space: nowrap; padding-left: 100%; animation: ticker 32s linear infinite; } @keyframes ticker { to { transform: translateX(-100%); } }
  .cols { display: flex; gap: 10px; align-items: flex-start; }
  nav { width: 160px; flex: none; background: #ffffcc; border: 4px outset #cccc99; padding: 6px; font-size: 14px; }
  .site :global(.cap) { background: #000080; color: #fff; font: 700 13px var(--web,) Arial, sans-serif; padding: 2px 6px; margin-bottom: 4px; }
  ul { margin: 0 0 10px; padding-left: 18px; } nav form { display: flex; flex-direction: column; gap: 4px; margin-bottom: 10px; } nav input { width: 100%; }
  .best { text-align: center; font-size: 12px; border: 2px dashed #990000; padding: 4px; margin: 0; }
  main { flex: 1; min-width: 0; background: #fff; border: 4px outset #c0c0c0; padding: 12px; }
  .pick { display: flex; flex-wrap: wrap; gap: 14px; align-items: center; background: #ffff99; border: 3px double #ff6600; padding: 12px; } .pick > div:last-child { flex: 1; min-width: 180px; } .pick p { margin: 6px 0 0; }
  .burst { background: #ff0000; color: #ffff00; font: 700 13px/1.2 var(--web,) Arial, sans-serif; padding: 8px; text-align: center; rotate: -8deg; border: 2px solid #ffff00; outline: 2px solid #ff0000; }
  .rainbow { height: 5px; margin: 12px 0; border: 0; background: linear-gradient(90deg, red, orange, yellow, lime, cyan, blue, magenta); }
  .az { margin: 0; line-height: 1.7; } .nb { white-space: nowrap; }
  .site :global(.results td) { padding: 8px; vertical-align: top; border-bottom: 1px solid #c0c0c0; } .site :global(.ico) { width: 48px; }
  .site :global(.hero td) { padding-right: 14px; } .site :global(.got) { background: #006600; color: #fff; font: 700 10px var(--web,) Arial, sans-serif; padding: 1px 4px; } .site :global(.got2) { color: #006600; font-weight: 700; }
  .site :global(.md), .site :global(.md *:not(pre, code)) { font-family: inherit; }
  .site :global(.noteb) { background: #ffffcc; border: 1px solid #999900; padding: 8px; margin-bottom: 10px; }
  .site :global(.order) { background: #e8e8e8; border: 3px ridge #c0c0c0; padding: 8px; margin-bottom: 12px; }
  .site :global(.fields) { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 8px 12px; align-items: baseline; padding: 6px; } .site :global(.fields input) { width: 100%; max-width: 340px; } .site :global(.fields small) { display: block; color: #505050; }
  .site :global(.order textarea) { width: 100%; margin: 2px 0 8px; }
  .site :global(.buy) { font: 700 15px var(--web,) Arial, sans-serif; color: #fff; background: #ff6600; padding: 6px 16px; margin: 4px 6px; } .site :global(.free) { color: #cc0000; font-size: 18px; }
  pre { overflow: auto; background: #000; color: #00ff00; padding: 8px; font: 12px var(--web,) 'Courier New', monospace; } .site :global(summary) { color: #0000ff; }
  footer { text-align: center; color: #fff; padding-top: 6px; } footer a { color: #66ffff; } .counter { background: #000; color: #ff3300; font: 700 16px var(--web,) 'Courier New', monospace; letter-spacing: 3px; padding: 1px 4px; border: 2px inset #808080; }
  :global(.w620) .cols { flex-direction: column; } :global(.w620) nav { width: 100%; } :global(.w620) .inner nav { order: 1; } :global(.w620) main { width: 100%; }
  @media (prefers-reduced-motion: reduce) { .ticker span { animation: none; padding-left: 6px; } .throb.busy :global(svg) { animation: none; } }
  .new { text-align: center; margin: 12px 0 0; }
</style>
