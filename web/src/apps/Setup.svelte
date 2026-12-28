<script lang="ts">
  // Storage Setup Wizard: from a set of disks to a finished layout.
  import { every, t } from '../lib/i18n'
  import { get } from '../lib/api'
  import { showError } from '../lib/dialogs.svelte'
  import { bytes } from '../lib/format'
  import { layouts, type Choice, type Goal, type Layout } from '../lib/layouts'
  import { dataDisks, diskRef, freeDisks, freeFolder, job } from '../lib/storage'
  import type { Device, Overview } from '../lib/types'
  import { close, type Win } from '../lib/wm.svelte'
  import EraseLock from '../ui/EraseLock.svelte'
  import Icon from '../ui/Icon.svelte'
  let { win, done }: { win: Win; done?: () => void } = $props()
  let o = $state<Overview | null>(null)
  let step = $state(0)
  let picked = $state<string[]>([])
  let goal = $state<Goal>('media')
  let chosen = $state('')
  let folder = $state('')
  let confirm = $state('')
  const load = () => get<Overview>('/disks').then((x) => (o = x), showError)
  load()

  const free = $derived(o ? freeDisks(o) : [])
  const member = $derived(new Set([...(o?.parity?.data ?? []), ...(o?.parity?.parity ?? [])].map((d) => d.path)))
  const kept = $derived(o ? dataDisks(o).filter((d) => !d.pool && !member.has(d.mounts[0]!)) : [])
  const key = (d: Device) => d.path
  const choices = $derived<Choice[]>([...free.filter((d) => picked.includes(key(d))).map((d) => ({ name: d.name, size: d.size })), ...kept.filter((d) => picked.includes(key(d))).map((d) => ({ name: d.name, size: d.total, mount: d.mounts[0] }))])
  const list = $derived(layouts(choices, goal).map((l) => (o?.parity && l.parity.length ? { ...l, why: t`Disk Protection is already set up. Set up the new disks first, then add them there.` } : l)))
  const layout = $derived<Layout | undefined>(list.find((l) => l.id === chosen && !l.why) ?? list.find((l) => !l.why))
  const erase = $derived(layout?.erase ?? [])
  const names = $derived(confirmOrder(layout).join(' '))
  const raid = $derived(layout?.id.startsWith('raid') ?? false)
  const snap = $derived(layout?.id.startsWith('snapraid') ?? false)
  const need = $derived(!o || !layout ? [] : [...(raid && !o.hasMdadm ? ['mdadm'] : []), ...(layout.data.length > 1 && !raid && !o.hasMergerfs ? ['mergerfs'] : []), ...(snap && !o.hasSnapraid ? ['snapraid'] : [])])
  const goals: [Goal, string, string][] = [
    ['space', t`As much space as possible`, t`No protection. If a disk fails, the files on it are lost.`],
    ['media', t`Films, music and photos that survive a failed disk`, t`One disk protects the others. Protection is updated every night. The disks can have different sizes.`],
    ['always', t`Documents and apps that must survive at every moment`, t`RAID. Everything is always protected, but all disks are erased and only the size of the smallest one counts.`],
  ]
  /** Disks in the order in which the server formats them. */
  function confirmOrder(l?: Layout): string[] {
    return !l ? [] : l.id.startsWith('raid') ? l.data.map((d) => d.name) : [...l.data, ...l.parity].filter((d) => !d.mount).map((d) => d.name)
  }
  function next() {
    step++
    if (step === 2) chosen = ''
    if (step === 3 && o) {
      confirm = ''
      folder = layout!.data.length === 1 && !raid ? freeFolder(o, 'disk') : raid ? freeFolder(o, 'raid') : o.pools.some((p) => p.mountpoint === '/mnt/storage') ? freeFolder(o, 'storage') : '/mnt/storage'
    }
  }
  async function finish() {
    if (!o || !layout) return
    const l = $state.snapshot(layout) as Layout, over = o, typed = confirm
    for (const tool of need) if (!(await job('/tools/' + tool, {}, t`Storage Setup Wizard`))) return
    const disk = (name: string) => over.disks.find((d) => d.name === name)!
    const body: Record<string, unknown> = { confirm: typed }
    let parts: { path: string }[] = []
    if (raid) body.array = { name: 'raid', level: Number(l.id.slice(4)), fstype: 'ext4', mountAt: folder, disks: l.data.map((d) => diskRef(disk(d.name))) }
    else {
      const taken: string[] = [folder]
      const place = (c: Choice, stem: string) => {
        if (c.mount) return { path: c.mount }
        const path = l.data.length === 1 && stem === 'disk' && !snap ? folder : freeFolder(over, stem, taken)
        taken.push(path)
        formats.push({ ...diskRef(disk(c.name)), fstype: 'ext4', label: '', mountAt: path })
        return { path }
      }
      const formats: object[] = []
      parts = l.data.map((c) => place(c, 'disk'))
      const parity = l.parity.map((c) => place(c, 'parity'))
      body.formats = formats
      if (parts.length > 1) body.pool = { mountpoint: folder, policy: 'mfs', minFree: '20G', branches: parts.map((x) => ({ ...x, mode: t`RW` })) }
      if (snap) body.parity = { data: parts.map((x) => ({ ...x, name: '' })), parity: parity.map((x) => ({ ...x, name: '' })), schedule: { every: 'day', hour: 4, minute: 0, weekday: 0, day: 1 }, maxGone: 50, scrub: true }
    }
    close(win)
    await job('/disks/plan', body, t`Storage Setup Wizard`)
    done?.()
  }
</script>

<div class="wizard">
  <div class="art"><Icon name="pool" size={96} /></div>
  <div class="page">
    {#if !o}<p>{t`Looking for disks...`}</p>
    {:else if step === 0}
      <b>{t`Which disks do you want to use?`}</b>
      <div class="sunken grow disks">
        {#if free.length}<p class="muted">{t`Free disks. These can be erased:`}</p>{/if}
        {#each free as d (d.path)}<label class="check"><input type="checkbox" value={key(d)} bind:group={picked} /><span><b>{d.name}</b> {d.model}, {bytes(d.size)}{d.serial ? t`, serial ${d.serial}` : ''}</span></label>{/each}
        {#if kept.length}<p class="muted">{t`Disks in use. These keep their files:`}</p>{/if}
        {#each kept as d (d.path)}<label class="check"><input type="checkbox" value={key(d)} bind:group={picked} /><span><b>{d.mounts[0]}</b> {t`${d.name}, ${bytes(d.free)} free of ${bytes(d.total)}`}</span></label>{/each}
        {#if !free.length && !kept.length}<p>{t`No disks besides the system disk were found.`}</p>{/if}
      </div>
      <p class="muted">{t`Nothing is changed until the last step.`}</p>
    {:else if step === 1}
      <b>{t`What matters most?`}</b>
      {#each goals as [id, name, text] (id)}<label class="option"><input type="radio" value={id} bind:group={goal} /><span><b>{name}</b><br />{text}</span></label>{/each}
    {:else if step === 2}
      <b>{t`Suggested layout`}</b>
      {#each list as l (l.id)}
        <label class={['option', { dim: l.why }]}><input type="radio" value={l.id} checked={layout?.id === l.id} disabled={!!l.why} onchange={() => (chosen = l.id)} />
          <span><b>{l.title}</b><br />{#if l.why}{l.why}{:else}{l.text}<br />{t`Usable space:`} <b>{bytes(l.usable)}</b>. {t`Disks that can fail:`} <b>{l.survives || t`none`}</b>.<br />{l.erase.length ? t`Will be erased: ${l.erase.join(', ')}.` : t`Nothing is erased.`}{l.parity.length ? t` Protection: ${l.parity.map((d) => d.name).join(', ')}.` : ''}{/if}</span></label>
      {/each}
      {#if !layout}<p class="note">{t`None of these work with the chosen disks. Go back and choose other disks, or something else that matters.`}</p>{/if}
    {:else if layout}
      <b>{t`Ready to set up: ${layout.title}`}</b>
      <div class="form"><label for="f{win.id}">{t`Folder:`}</label><input id="f{win.id}" type="text" bind:value={folder} spellcheck="false" /></div>
      <p>{t`${bytes(layout.usable)} of space.`} {!layout.survives ? t`If a disk fails, the files on it are lost.` : snap ? t`Disks that can fail without losing files that were there at the last nightly update: ${layout.survives}.` : t`Disks that can fail without losing files: ${layout.survives}.`} {t`This is not a backup: deleted files are gone.`}</p>
      {#if need.length}<p class="muted">{t`${every(need)} will be installed first.`}</p>{/if}
      {#if erase.length}
        {#if !o.erasing}<EraseLock unlocked={load} />{/if}
        <div class="note"><b>{t`These disks will be erased:`}</b><ul>{#each erase as n (n)}{const d = $derived(o.disks.find((x) => x.name === n))}<li><b>{n}</b> {d?.model} {bytes(d?.size ?? 0)}{d?.serial ? t`, serial ${d.serial}` : ''}</li>{/each}</ul></div>
        <label for="c{win.id}">{t`Type`} <b>{names}</b> {t`to confirm:`}</label><input id="c{win.id}" type="text" bind:value={confirm} autocomplete="off" disabled={!o.erasing} />
      {:else}<p>{t`Nothing is erased. The disks keep their files.`}</p>{/if}
    {/if}
  </div>
</div>
<hr />
<div class="row end" style="padding: 6px 10px 8px">
  <button disabled={step === 0} onclick={() => step--}>{t`< Back`}</button>
  {#if step < 3}<button class="default" disabled={!choices.length || (step === 2 && !layout)} onclick={next}>{t`Next >`}</button>
  {:else}<button class="default" disabled={!folder || (erase.length > 0 && (!o?.erasing || confirm.trim().replace(/\s+/g, ' ') !== names))} onclick={finish}>{t`Finish`}</button>{/if}
  <button onclick={() => close(win)}>{t`Cancel`}</button>
</div>

<style>
  .wizard { flex: 1; min-height: 0; display: flex; gap: 14px; padding: 12px; }
  .art { width: 120px; flex: none; background: var(--art); box-shadow: var(--sunken); display: grid; place-items: center; }
  .page { flex: 1; min-width: 0; overflow: auto; display: flex; flex-direction: column; gap: 8px; } .page p { margin: 0; }
  .disks { min-height: 90px; overflow: auto; padding: 5px; } .disks label, .disks p { margin-bottom: 5px; }
  .option { display: flex; gap: 8px; align-items: flex-start; padding: 4px 0; }
  .note { padding: 6px; background: var(--tip); color: var(--tip-text); border: 1px solid var(--tip-line); } ul { margin: 4px 0 0; padding-left: 18px; }
  :global(.w480) .art { display: none; }
</style>
