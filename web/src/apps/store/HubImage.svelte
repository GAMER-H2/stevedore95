<script lang="ts">
  // The page of an image on Docker Hub, with a form to install it.
  import type { Snippet } from 'svelte'
  import { get, q } from '../../lib/api'
  import { count, date } from '../../lib/format'
  import { t } from '../../lib/i18n'
  import { withoutHtml } from '../../lib/markdown'
  import { server } from '../../lib/state.svelte'
  import type { AppSetup, HubImage } from '../../lib/types'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Markdown from '../../ui/Markdown.svelte'
  import Rich, { SLOT } from '../../ui/Rich.svelte'
  import AppForm from './AppForm.svelte'
  interface About extends HubImage { publisher: string; readme: string; updated: string; tags: string[] }
  interface Suggestion { setup: AppSetup; web: number; variables: { key: string; value: string }[]; compose?: string; networks: string[] }
  let { id, name, busy, link, install, example }: { id: number; name: string; busy: boolean; link: Snippet<[to: string, text: string]>; install: (e: SubmitEvent, path: string, body: object) => void; /** Goes to the page for compose files. */ example: (name: string, compose: string) => void } = $props()
  // svelte-ignore state_referenced_locally
  const own = name.split('/').at(-1)!.replace(/[^a-z0-9_-]/g, '-')
  const site = $derived(name.includes('/') ? `https://hub.docker.com/r/${name}` : `https://hub.docker.com/_/${name}`)
  let about = $state<About | null>(null)
  let s = $state<Suggestion | null>(null)
  let form = $state({ name: own, title: '', web: 0, scheme: 'http' })
  let tag = $state('')
  let error = $state('')
  const ports = $derived([...new Set((s?.setup.ports ?? []).filter((p) => p.protocol === 'tcp' && /^\d+$/.test(p.container)).map((p) => +p.container))])
  // svelte-ignore state_referenced_locally
  get<About>('/hub/image?name=' + q(name)).then((a) => {
    about = a
    tag = a.tags[0] ?? ''
    if (!tag) error = t`This image has no version for the processor of this server.`
  }, (e) => (error = e.message))
  $effect(() => {
    if (!tag) return
    let over = false
    if (s) return void (s.setup.image = `${name}:${tag}`) // what was entered stays
    error = ''
    get<Suggestion>(`/hub/setup?name=${q(name)}&tag=${q(tag)}`).then((x) => {
      if (over) return
      s = x
      form.web = x.web
      form.scheme = x.web === 443 || x.web === 8443 ? 'https' : 'http'
    }, (e) => over || (error = e.message))
    return () => (over = true)
  })
  function add(v: { key: string; value: string }) {
    s!.setup.env.push({ ...v })
    s!.variables = s!.variables.filter((x) => x.key !== v.key)
  }
</script>

{#if about}
  <table class="hero"><tbody><tr><td><AppIcon src={own} size={64} /></td><td><h2>{name}</h2>{#if about.official}<span class="got">{t`OFFICIAL`}</span> {/if}<i>{about.description}</i></td></tr></tbody></table>
  <p><Rich text={t`By ${SLOT}, ${count(about.pulls)} downloads, updated ${date(about.updated)}.`}>{@render link('by/' + about.publisher, about.publisher)}</Rich> <a href={site} target="_blank" rel="noopener noreferrer">{t`Page on Docker Hub`}</a></p>
  {#if !about.official}<div class="noteb"><b>{t`Good to know:`}</b> {t`Anyone can put images on Docker Hub, and nobody has checked this one. Install it only if you trust who made it.`}</div>{/if}
  {#if s?.compose}<div class="noteb">{t`The maker has an example with several containers, such as a database.`} <button onclick={() => example(own, s!.compose!)}>{t`Use the example`}</button></div>{/if}
  {#if error}<p class="got2">{error}</p>{/if}
  {#if s}
    <form class="order" onsubmit={(e) => install(e, '/hub/install', { ...form, web: ports.includes(form.web) || s!.setup.network === 'host' ? form.web : 0, site, setup: s!.setup })}>
      <div class="cap">{t`Order form`}</div>
      <div class="fields">
        <label for="hn{id}">{t`Name:`}</label><input id="hn{id}" type="text" bind:value={form.name} pattern="[a-z0-9][a-z0-9_\-]*" title={t`Lowercase letters, numbers, - and _`} required />
        <label for="ht{id}">{t`Title:`}</label><input id="ht{id}" type="text" bind:value={form.title} placeholder={form.name} />
        <label for="hv{id}">{t`Version:`}</label><select id="hv{id}" bind:value={tag}>{#each about.tags as x (x)}<option value={x}>{x}</option>{/each}</select>
        <label for="hw{id}">{t`Web page:`}</label><span class="row page"><select bind:value={form.scheme} aria-label={t`Kind`}><option value="http">http://</option><option value="https">https://</option></select><select id="hw{id}" bind:value={form.web}><option value={0}>{t`#page None`}</option>{#each ports as n (n)}<option value={n}>{t`port ${n} in the container`}</option>{/each}</select></span>
      </div>
      <h3>{t`Network`}</h3><AppForm {id} part="network" bind:setup={s.setup} networks={s.networks} />
      <h3>{t`Folders`}</h3><AppForm {id} part="folders" bind:setup={s.setup} networks={s.networks} dir={`${server.settings?.stacksDir}/${form.name}`} />
      <h3>{t`Variables`}</h3><AppForm {id} part="variables" bind:setup={s.setup} networks={s.networks} />
      {#if s.variables.length}<p>{t`Others that the description mentions:`} {#each s.variables as v (v.key)}<button type="button" class="mini" onclick={() => add(v)}>+ {v.key}</button> {/each}</p>{/if}
      <details><summary>{t`Advanced`}</summary><AppForm {id} part="advanced" bind:setup={s.setup} networks={s.networks} /></details>
      {#if server.stacks.some((x) => x.name === form.name)}<p class="got2">{t`You already have an app called ${form.name}. To install a second copy, choose another name and another port.`}</p>{/if}
      <button class="buy" disabled={busy}>{busy ? t`Installing...` : t`INSTALL NOW!`}</button> <b class="free">{t`Only $0.00!`}</b>
    </form>
  {:else if !error}<p>{t`Loading...`}</p>{/if}
  {#if about.readme}<h3>{t`Description`}</h3><Markdown text={withoutHtml(about.readme)} />{/if}
{:else}<p>{error || t`Loading...`}</p>{/if}

<style>
  .page { min-width: 0; } .page select:last-child { min-width: 0; flex: 0 1 auto; } details { margin: 10px 0; } summary { margin-bottom: 6px; } h3 { margin-top: 14px; } .mini { margin: 2px 0; }
</style>
