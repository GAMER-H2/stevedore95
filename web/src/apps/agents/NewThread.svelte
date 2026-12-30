<script lang="ts">
  // Starts a conversation.
  import { accessNames, efforts, modelsAt, nameOf, setup, signIn } from '../../lib/agents'
  import { get, post, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { composing } from '../../lib/keyboard'
  import { t, tr } from '../../lib/i18n'
  import { scale } from '../../lib/look/scale.svelte'
  import { openSettings } from '../../lib/programs'
  import { isAdmin } from '../../lib/session.svelte'
  import type { Access, Agent, AgentID, Agents, Thread } from '../../lib/types'
  import type { Win } from '../../lib/windows/wm.svelte'
  import PathInput from '../../ui/PathInput.svelte'
  let { win, o, folder: wanted, drafts, done, changed }: { win: Win; o: Agents; folder?: string; drafts: Record<string, string>; done: (x: Thread) => void; changed: () => Promise<unknown> } = $props()
  type Where = 'own' | 'project' | 'server'
  const KEY = 's95-agent'
  const last = JSON.parse(localStorage.getItem(KEY) ?? '{}') as { agent?: AgentID; models?: Record<string, string>; effort?: string; folder?: string; address?: string }
  let agent = $state<AgentID>(last.agent ?? 'claude')
  let models = $state<Record<string, string>>(last.models ?? {})
  let effort = $state(last.effort ?? '')
  // svelte-ignore state_referenced_locally
  let where = $state<Where>(wanted ? 'project' : 'own')
  // svelte-ignore state_referenced_locally
  let folder = $state(wanted || (last.folder ?? ''))
  let access = $state<Access>('sandbox')
  let copy = $state(true)
  /** Another server for local models than the one in Settings, just for this conversation. */
  let other = $state(false)
  let address = $state(last.address ?? '')
  let found = $state<{ models: Agent['models']; error?: string } | null>(null)
  let busy = $state(false)
  let look = $state<{ git: boolean; boxed: string } | null>(null)

  const a = $derived(o.agents.find((y) => y.id === agent) ?? o.agents[0]!)
  const elsewhere = $derived(a.id === 'local' && other && isAdmin())
  const list = $derived(elsewhere ? (found?.models ?? []) : a.models)
  const model = $derived(list.some((m) => m.id === models[a.id]) ? models[a.id]! : a.id === 'local' ? (list[0]?.id ?? '') : '')
  const boxed = $derived(where === 'server' ? t`An agent in a sandbox can't reach the server.` : where === 'project' && look?.boxed ? tr(look.boxed) : '')
  /** What it will be: not every choice is there for every place. */
  const now = $derived<Access>(!isAdmin() ? 'sandbox' : boxed && access === 'sandbox' ? 'ask' : access)
  const program = $derived(a.id === 'local' ? 'codex' : a.id)
  const signed = $derived(now === 'sandbox' ? a.signedIn.sandbox : a.signedIn.server)
  const missing = $derived(now === 'sandbox' && !o.docker ? 'docker' : !a.version ? 'program' : now === 'sandbox' && !o.sandbox ? 'sandbox' : !signed ? 'login' : a.id === 'local' && !list.length ? 'model' : '')
  const text = $derived(drafts.new ?? '')
  const folders = $derived([...new Set(o.threads.map((x) => x.folder).filter(Boolean))].slice(0, 12))

  $effect(() => {
    const path = where === 'project' ? folder.trim() : ''
    look = null
    if (!path.startsWith('/')) return
    const timer = setTimeout(() => get<NonNullable<typeof look>>('/agents/look?folder=' + q(path)).then((l) => path === folder.trim() && (look = l), () => {}), 250)
    return () => clearTimeout(timer)
  })

  $effect(() => {
    const at = elsewhere ? address.trim() : ''
    found = null
    if (!at) return
    let over = false
    const timer = setTimeout(async () => {
      const now = await modelsAt(at).then((models) => ({ models }), (e) => ({ models: [], error: (e as Error).message }))
      if (!over) found = now
    }, 400)
    return () => (over = true, clearTimeout(timer))
  })

  const helps: Record<Access, string> = {
    sandbox: t`Works by itself in a container. It sees only its folder and the internet, not the server or your network.`,
    ask: t`Works on the server, and asks you before it changes something or runs a command.`,
    full: t`Works on the server and does anything without asking, also as root.`,
  }
  const ideas: Record<Where, [string, string][]> = {
    own: [],
    project: [],
    server: [
      [t`New Docker app`, t`Set up a new Docker app that shows in Stevedore95. I want: `],
      [t`Program for the desktop`, t`Make a program for the desktop of Stevedore95, and install it. It should: `],
      [t`Look for problems`, t`Look for problems on this server: failed services, disks that are filling up, containers that keep restarting. Change nothing, and tell me what you would do.`],
    ],
  }
  async function start(e: SubmitEvent) {
    e.preventDefault()
    if (busy || missing || !text.trim()) return
    busy = true
    try {
      const x = await post<Thread>('/agents/threads', { agent: a.id, model, effort, access: now, modelServer: elsewhere ? address.trim() : '', server: where === 'server', folder: where === 'project' ? folder.trim() : '', copy, text })
      localStorage.setItem(KEY, JSON.stringify({ agent: a.id, models, effort, folder: where === 'project' ? folder.trim() : last.folder, address: address.trim() }))
      drafts.new = ''
      done(x)
    } catch (err) {
      showError(err, t`Agents`)
    }
    busy = false
  }
  const install = async (what: string) => (await setup(what), await changed())
  function key(e: KeyboardEvent) {
    if (e.key !== 'Enter' || e.shiftKey || composing(e) || scale.touch) return
    e.preventDefault()
    ;(e.currentTarget as HTMLElement).closest('form')!.requestSubmit()
  }
</script>

<form class="panel body col" onsubmit={start}>
  {#if missing}
    <div class="tip">
      {#if missing === 'docker'}<span class="grow">{t`The sandbox needs Docker, which isn't installed.`}</span>
      {:else if missing === 'program'}<span class="grow">{program === 'claude' ? t`Claude Code isn't installed yet. It comes from Anthropic.` : a.id === 'local' ? t`Local models are used through Codex, which isn't installed yet. It comes from OpenAI.` : t`Codex isn't installed yet. It comes from OpenAI.`}</span>{#if isAdmin()}<button type="button" onclick={() => install(program)}>{t`Install`}</button>{/if}
      {:else if missing === 'sandbox'}<span class="grow">{t`The sandbox isn't set up yet. This downloads about 300 MB.`}</span>{#if isAdmin()}<button type="button" onclick={() => install('sandbox')}>{t`Set up`}</button>{/if}
      {:else if missing === 'login'}<span class="grow">{now === 'sandbox' ? t`Sign in to ${a.name} with your subscription or API key. The sandbox has a sign-in of its own.` : t`Sign in to ${a.name} on the server with your subscription or API key.`}</span><button type="button" onclick={() => signIn(a, now === 'sandbox')}>{t`Sign in...`}</button>
      {:else if elsewhere}<span class="grow">{!address.trim() ? t`Enter the address of a server with local models below.` : (found?.error ?? t`Looking for models...`)}</span>
      {:else if isAdmin() && !o.modelServer}<span class="grow">{t`There is no server for local models yet. Set its address in Settings, or below for this conversation only.`}</span>
      {:else}<span class="grow">{t`The server for local models has no models yet.`}</span>{/if}
    </div>
  {/if}
  <label for="t{win.id}">{t`What should the agent do?`}</label>
  <textarea id="t{win.id}" class="readable" rows="5" bind:value={() => text, (v) => (drafts.new = v)} onkeydown={key}></textarea>
  {#if ideas[where].length}<div class="row wrap">{#each ideas[where] as [name, words] (name)}<button type="button" class="small" onclick={() => (drafts.new = words)}>{name}</button>{/each}</div>{/if}
  <fieldset><legend>{t`#agents Where`}</legend><div class="form">
    <label for="w{win.id}">{t`Works in:`}</label>
    <select id="w{win.id}" bind:value={where}><option value="own">{t`A new folder of its own`}</option><option value="project">{t`A folder or project`}</option>{#if isAdmin()}<option value="server">{t`This server`}</option>{/if}</select>
    {#if where === 'project'}
      {#if folders.length}<label for="r{win.id}">{t`Recent:`}</label><select id="r{win.id}" bind:value={() => (folders.includes(folder) ? folder : ''), (f) => f && (folder = f)}><option value=""></option>{#each folders as f (f)}<option value={f}>{f}</option>{/each}</select>{/if}
      <label for="f{win.id}">{t`Folder:`}</label><PathInput id="f{win.id}" bind:value={folder} placeholder="/home/..." />
      {#if look?.git && now === 'sandbox'}<span class="help">{t`A Git project: the agent gets a copy on a branch of its own.`}</span>
      {:else if look?.git}<label class="check second"><input type="checkbox" bind:checked={copy} />{t`Work on a copy, on a branch of its own`}</label>{/if}
    {/if}
  </div></fieldset>
  {#if isAdmin()}<fieldset><legend>{t`Access`}</legend>
    {#each ['sandbox', 'ask', 'full'] as const as k (k)}
      <label class="check access"><input type="radio" name="a{win.id}" checked={now === k} disabled={k === 'sandbox' && !!boxed} onchange={() => (access = k)} /><span><b>{accessNames[k]}</b><br />{k === 'sandbox' && boxed ? boxed : helps[k]}</span></label>
    {/each}
  </fieldset>{:else}<p class="muted">{helps.sandbox}</p>{/if}
  <fieldset><legend>{t`Agent`}</legend><div class="form">
    <label for="g{win.id}">{t`Agent:`}</label><select id="g{win.id}" bind:value={() => a.id, (v) => (agent = v)}>{#each o.agents as y (y.id)}<option value={y.id}>{nameOf(y)}</option>{/each}</select>
    {#if a.id === 'local' && isAdmin()}
      <label for="s{win.id}">{t`Server:`}</label><div class="row"><select id="s{win.id}" class="grow" bind:value={other}><option value={false}>{t`As in Settings (${o.modelServer || t`not set`})`}</option><option value={true}>{t`Another one, for this conversation only`}</option></select>
        <button type="button" class="small" onclick={() => openSettings('apps', 'agents')}>{t`Settings...`}</button></div>
      {#if other}<label for="u{win.id}">{t`Address:`}</label><input id="u{win.id}" type="text" bind:value={address} placeholder="http://gaming-pc:11434" spellcheck="false" />{/if}
    {/if}
    <label for="m{win.id}">{t`Model:`}</label><select id="m{win.id}" bind:value={() => model, (v) => (models[a.id] = v)}>{#if a.id !== 'local'}<option value="">{t`Usual model`}</option>{/if}{#each list as m (m.id)}<option value={m.id}>{m.name}</option>{/each}</select>
    <label for="e{win.id}">{t`Effort:`}</label><select id="e{win.id}" bind:value={effort}>{#each efforts as [v, name] (v)}<option value={v}>{name}</option>{/each}</select>
  </div></fieldset>
  <div class="row end"><button class="default" disabled={busy || !!missing || !text.trim() || (where === 'project' && !folder.trim())}>{t`Start`}</button></div>
</form>

<style>
  form { gap: 8px; } form > :global(*) { flex: none; } fieldset, p { margin: 0; }
  .small, select { min-width: 0; } .second { grid-column: 2; } .access { align-items: flex-start; margin-bottom: 6px; } .access:last-child { margin: 0; }
</style>
