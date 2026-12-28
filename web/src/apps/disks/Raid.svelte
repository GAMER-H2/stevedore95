<script lang="ts">
  import { t } from '../../lib/i18n'
  import { bytes } from '../../lib/format'
  import { layouts } from '../../lib/windows/layouts'
  import { diskRef, freeDisks, freeFolder, job } from '../../lib/storage'
  import type { Overview } from '../../lib/types'
  import { close, type Win } from '../../lib/windows/wm.svelte'
  import EraseLock from './EraseLock.svelte'
  import Icon from '../../ui/Icon.svelte'
  let { win, overview, done }: { win: Win; overview: Overview; done: () => void } = $props()
  // svelte-ignore state_referenced_locally
  let erasing = $state(overview.erasing)
  let picked = $state<string[]>([])
  let level = $state(1)
  let name = $state('raid')
  let fstype = $state('ext4')
  // svelte-ignore state_referenced_locally
  let mountAt = $state(freeFolder(overview, 'raid'))
  let confirm = $state('')
  const free = $derived(freeDisks(overview))
  const disks = $derived(free.filter((d) => picked.includes(d.name)))
  const choices = $derived(disks.map((d) => ({ name: d.name, size: d.size })))
  const levels = [[1, t`RAID 1: every disk holds everything`], [5, t`RAID 5: one disk may fail`], [6, t`RAID 6: any two disks may fail`], [10, t`RAID 10: one disk of each pair may fail`]] as const
  const need = { 1: 2, 5: 3, 6: 4, 10: 4 } as Record<number, number>
  const layout = $derived(choices.length > 1 ? [...layouts(choices.slice(0, 2), 'always'), ...layouts(choices, 'always')].filter((l) => l.id === `raid${level}`).at(-1) : undefined)
  const small = $derived(Math.min(...disks.map((d) => d.size)))
  const usable = $derived(!disks.length ? 0 : level === 1 ? small : level === 10 ? (small * disks.length) / 2 : small * (disks.length - (level === 5 ? 1 : 2)))
  const why = $derived(disks.length < need[level]! ? t`Choose at least ${need[level]} disks.` : level === 10 && disks.length % 2 ? t`Choose an even number of disks.` : '')
  const names = $derived(disks.map((d) => d.name).join(' '))
  async function start() {
    close(win)
    await job('/disks/raid-create', { name, level, fstype, mountAt, confirm, disks: disks.map(diskRef) }, t`RAID`)
    done()
  }
</script>

<div class="body col">
  {#if !erasing}<EraseLock unlocked={() => ((erasing = true), done())} />{/if}
  <span>{t`Disks to use.`} <b>{t`Everything on them will be erased.`}</b></span>
  <div class="sunken grow disks">{#each free as d (d.name)}<label class="check"><input type="checkbox" value={d.name} bind:group={picked} /><span><b>{d.name}</b> {d.model}, {bytes(d.size)}{d.serial ? t`, serial ${d.serial}` : ''}</span></label>{:else}<p class="muted">{t`No free disks. Disks with something mounted can't be used.`}</p>{/each}</div>
  <div class="form">
    <label for="l{win.id}">{t`Kind:`}</label><select id="l{win.id}" bind:value={level}>{#each levels as [n, text] (n)}<option value={n}>{text}</option>{/each}</select>
    <label for="n{win.id}">{t`Name:`}</label><input id="n{win.id}" type="text" bind:value={name} maxlength="20" />
    <label for="t{win.id}">{t`Filesystem:`}</label><select id="t{win.id}" bind:value={fstype}><option value="ext4">{t`ext4 (recommended)`}</option><option value="xfs">{t`XFS (large files)`}</option></select>
    <label for="m{win.id}">{t`Folder:`}</label><input id="m{win.id}" type="text" bind:value={mountAt} />
  </div>
  <p>{why || t`Usable space: ${bytes(usable)}. ${layout?.text ?? ''}`}</p>
  {#if !why}<p class="muted"><Icon name="info" /> {t`RAID keeps the files available when a disk fails. It doesn't bring back deleted files, so it is not a backup.`}</p>
    <label for="c{win.id}">{t`Type`} <b>{names}</b> {t`to confirm:`}</label><input id="c{win.id}" type="text" bind:value={confirm} autocomplete="off" disabled={!erasing} />{/if}
  <div class="row end"><button disabled={!!why || !erasing || confirm.trim() !== names} onclick={start}>{t`Erase & Create`}</button><button onclick={() => close(win)}>{t`Cancel`}</button></div>
</div>

<style>.body { gap: 8px; } p { margin: 0; } .disks { overflow: auto; padding: 5px; min-height: 60px; } .disks label { margin-bottom: 4px; }</style>
