<script lang="ts">
  import { t } from '../../lib/i18n'
  import { containerAction } from '../../lib/actions'
  import { get, post } from '../../lib/api'
  import { confirm, showError } from '../../lib/dialogs.svelte'
  import { bytes } from '../../lib/format'
  import { isAdmin, session } from '../../lib/session.svelte'
  import { poll, server } from '../../lib/state.svelte'
  import type { Process, Usage } from '../../lib/types'
  import AppIcon from '../../ui/AppIcon.svelte'
  import Graphs from './Graphs.svelte'
  import type { Win } from '../../lib/windows/wm.svelte'
  import { showMenu } from '../../ui/menu.svelte'

  let { win, tab: first = 'apps' }: { win: Win; tab?: 'apps' | 'procs' } = $props()
  // svelte-ignore state_referenced_locally
  let tab = $state(first)
  // svelte-ignore state_referenced_locally
  win.keep = () => ({ tab })
  let usage = $state<Usage[] | null>(null)
  let procs = $state<Process[] | null>(null)
  let error = $state('')
  let picked = $state('')
  let find = $state('')
  let kernel = $state(false)
  type Sort = { by: string; desc: boolean }
  let sorts = $state<{ apps: Sort; procs: Sort }>({ apps: { by: 'cpu', desc: true }, procs: { by: 'cpu', desc: true } })

  async function load() {
    try {
      if (tab === 'apps') usage = await get<Usage[]>('/usage')
      else procs = await get<Process[]>('/processes')
      error = ''
    } catch (e) {
      error = (e as Error).message
    }
  }
  $effect(() => {
    void tab // start again when switching tabs
    return poll(load, 2000)
  })

  const app = (id?: string) => server.containers.find((c) => c.id === id)
  const appRows = $derived((usage ?? []).map((u) => ({ ...u, title: app(u.id)?.title ?? u.name, net: u.down + u.up, disk: u.read + u.write })))
  const procRows = $derived((procs ?? []).map((p) => ({ ...p, app: app(p.container)?.title ?? '' }))
    .filter((p) => (kernel || !p.kernel) && (!find || `${p.name} ${p.command} ${p.user} ${p.app} ${p.pid}`.toLowerCase().includes(find.toLowerCase()))))
  function sorted<T extends Record<string, any>>(rows: T[], s: Sort): T[] {
    return [...rows].sort((a, b) => {
      const x = a[s.by], y = b[s.by]
      return (typeof x === 'number' ? x - y : String(x).localeCompare(String(y))) * (s.desc ? -1 : 1)
    })
  }
  const sort = $derived(sorts[tab])
  const by = (key: string, numeric: boolean) => (sorts[tab] = { by: key, desc: sort.by === key ? !sort.desc : numeric })
  const columns = {
    apps: [['title', t`App`], ['cpu', t`CPU`], ['mem', t`Memory`], ['net', t`Network`], ['disk', t`Disk`], ['procs', t`Processes`]],
    procs: [['name', t`Name`], ['pid', t`PID`], ['user', t`User`], ['cpu', t`CPU`], ['mem', t`Memory`], ['app', t`App`], ['command', t`Command`]],
  } as const
  const text = ['title', 'name', 'user', 'app', 'command']

  const proc = $derived(procs?.find((p) => `${p.pid}:${p.started}` === picked))
  const cont = $derived(app(picked))
  const mayStop = $derived(isAdmin() || !!session.user?.runApps)
  async function endProcess(p: Process, force = false) {
    const from = app(p.container)
    const ok = await confirm(`${force ? t`Force ${p.name} (${p.pid}) to stop right now?` : t`End ${p.name} (${p.pid})?`}\n\n${from ? t`It belongs to the app ${from.title}.` + ' ' : ''}${t`Anything it hasn't saved is lost, and the server may become unstable if it is a system program.`}`, t`End Process`, force ? t`Force end` : t`End process`, 'warning')
    if (ok) await post(`/processes/${p.pid}/end`, { started: p.started, force }).then(load, showError)
  }
  async function endApp() {
    if (cont && (await confirm(t`Stop ${cont.title}?\n\nPeople using it are disconnected. You can start it again from the desktop.`, t`Stop App`, t`Stop`, 'warning'))) await containerAction(cont, 'stop').then(load)
  }
  const pct = (n: number) => (n < 0.05 ? '0' : n < 10 ? n.toFixed(1) : Math.round(n)) + '%'
</script>

<div class="col manager">
  <Graphs />
  <div class="tabs" role="tablist">
    <button role="tab" aria-selected={tab === 'apps'} class={{ sel: tab === 'apps' }} onclick={() => ((tab = 'apps'), (picked = ''))}>{t`Apps`}</button>
    {#if isAdmin()}<button role="tab" aria-selected={tab === 'procs'} class={{ sel: tab === 'procs' }} onclick={() => ((tab = 'procs'), (picked = ''))}>{t`Processes`}</button>{/if}
  </div>
  <div class="sheet panel" role="tabpanel">
    {#if tab === 'procs'}<div class="row" style="margin-bottom: 6px"><label for="find">{t`Find:`}</label><input id="find" class="grow" type="text" bind:value={find} spellcheck="false" /><label class="check"><input type="checkbox" bind:checked={kernel} />{t`Show Linux kernel tasks`}</label></div>{/if}
    <div class="sunken scroll">
      <table class="list">
        <thead><tr>{#each columns[tab] as [key, label] (key)}
          <th class={{ num: !text.includes(key) }} aria-sort={sort.by === key ? (sort.desc ? 'descending' : 'ascending') : 'none'} onclick={() => by(key, !text.includes(key))}>{label}{sort.by === key ? (sort.desc ? ' v' : ' ^') : ''}</th>
        {/each}</tr></thead>
        <tbody>
          {#if tab === 'apps'}
            {#each sorted(appRows, sort) as u (u.id)}
              <tr class={{ sel: picked === u.id }} onclick={() => (picked = u.id)} oncontextmenu={(e) => ((picked = u.id), showMenu(e, [{ label: t`Stop...`, disabled: !mayStop, run: endApp }]))}>
                <td><AppIcon src={app(u.id)?.icon} size={16} />&nbsp; {u.title}</td>
                {#if u.error}<td colspan="5">{u.error}</td>{:else}
                  <td class="num">{pct(u.cpu)}</td><td class="num">{bytes(u.mem)}</td><td class="num" title={t`Received and sent since it started`}>{u.net ? `${bytes(u.down)} / ${bytes(u.up)}` : '-'}</td>
                  <td class="num" title={t`Read and written since it started`}>{bytes(u.read)} / {bytes(u.write)}</td><td class="num">{u.procs}</td>{/if}
              </tr>
            {:else}<tr><td colspan="6">{error || (usage ? t`No apps are running.` : t`Measuring...`)}</td></tr>{/each}
          {:else}
            {#each sorted(procRows, sort) as p (p.pid)}
              {const key = $derived(`${p.pid}:${p.started}`)}
              <tr class={{ sel: picked === key }} onclick={() => (picked = key)}
                oncontextmenu={(e) => ((picked = key), showMenu(e, [{ label: t`End Process...`, disabled: p.kernel, run: () => endProcess(p) }, { label: t`Force End...`, disabled: p.kernel, run: () => endProcess(p, true) }]))}>
                <td class="pname" title={p.name}>{p.name}</td><td class="num">{p.pid}</td><td>{p.user}</td><td class="num">{pct(p.cpu)}</td><td class="num">{bytes(p.mem)}</td><td>{p.app}</td><td class="cmd" title={p.command}>{p.command}</td>
              </tr>
            {:else}<tr><td colspan="7">{error || (procs ? t`Nothing matches.` : t`Measuring...`)}</td></tr>{/each}
          {/if}
        </tbody>
      </table>
    </div>
    <div class="row end" style="margin-top: 8px">
      {#if tab === 'apps'}{#if mayStop}<button disabled={!cont} onclick={endApp}>{t`Stop App`}</button>{/if}
      {:else}<button disabled={!proc || proc.kernel} onclick={() => proc && endProcess(proc)}>{t`End Process`}</button>{/if}
    </div>
  </div>
  <div class="status"><span class="grow">{tab === 'apps' ? t`Apps: ${appRows.length}` : t`Processes: ${procRows.length}`}</span></div>
</div>

<style>
  .manager { flex: 1; min-height: 0; padding: 6px 6px 0; }
  .sheet { flex: 1; min-height: 0; padding: 8px; display: flex; flex-direction: column; }
  .scroll { flex: 1; min-height: 0; overflow: auto; padding: 2px; }
  .num { text-align: right !important; font-variant-numeric: tabular-nums; }
  .pname { max-width: 150px; } .cmd { width: 100%; min-width: 120px; max-width: 120px; } .pname, .cmd { overflow: hidden; text-overflow: ellipsis; }
</style>
