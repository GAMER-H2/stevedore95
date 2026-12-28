// What the Storage Setup Wizard can suggest for a set of disks.
import { every, t } from '../i18n'

export interface Choice {
  name: string
  size: number
  /** Where a disk with files on it is mounted. It keeps them. Without it, the disk is erased. */
  mount?: string
}
export interface Layout {
  id: 'merge' | 'snapraid' | 'snapraid2' | 'raid1' | 'raid5' | 'raid6' | 'raid10' | 'single'
  title: string
  text: string
  usable: number
  /** How many disks can fail without losing files. */
  survives: number
  erase: string[]
  data: Choice[]
  parity: Choice[]
  /** Why it can't be used with these disks. */
  why?: string
}

const sum = (l: Choice[]) => l.reduce((n, d) => n + d.size, 0)

function snapraid(disks: Choice[], count: number): Layout {
  const l: Layout = {
    id: count > 1 ? 'snapraid2' : 'snapraid', title: count > 1 ? t`Merged drive with two protection disks` : t`Merged drive with a protection disk`, survives: count,
    text: t`One big folder. Protection is updated every night, so files added since then are not covered yet. If more disks fail than it can take, the files on the other disks are still fine. Best for films, music and photos.`,
    usable: 0, erase: [], data: disks, parity: [],
  }
  const spare = disks.filter((d) => !d.mount).sort((a, b) => b.size - a.size)
  l.parity = spare.slice(0, count)
  l.data = disks.filter((d) => !l.parity.includes(d))
  const biggest = Math.max(0, ...l.data.map((d) => d.size))
  if (spare.length < count) l.why = count === 1 ? t`This needs an empty disk for the protection.` : t`This needs two empty disks for the protection.`
  else if (l.data.length < count) l.why = t`This needs more disks.`
  else if (l.parity.some((p) => p.size < biggest * 0.99)) l.why = t`The protection disk has to be at least as big as your biggest other disk.`
  l.usable = sum(l.data)
  l.erase = disks.filter((d) => !d.mount).map((d) => d.name)
  return l
}

function raid(level: 1 | 5 | 6 | 10, disks: Choice[]): Layout {
  const n = disks.length, small = Math.min(...disks.map((d) => d.size))
  const about = {
    1: [t`Mirror (RAID 1)`, t`Every disk holds the same files at every moment. The simplest and safest choice for two disks.`],
    5: [t`RAID 5`, t`Always up to date, and one disk can fail. If a second one fails before the first is replaced, everything is lost.`],
    6: [t`RAID 6`, t`Always up to date, and any two disks can fail. If more fail, everything is lost.`],
    10: [t`RAID 10`, t`Pairs of mirrored disks. Fast, always up to date, and one disk of each pair can fail.`],
  }[level]
  const need = { 1: 2, 5: 3, 6: 4, 10: 4 }[level]
  const kept = disks.filter((d) => d.mount)
  return {
    id: `raid${level}`, title: about[0]!, text: about[1]!, data: disks, parity: [], erase: disks.map((d) => d.name),
    survives: level === 1 ? n - 1 : level === 6 ? 2 : 1,
    usable: small * (level === 1 ? 1 : level === 5 ? n - 1 : level === 6 ? n - 2 : Math.floor(n / 2)),
    why: kept.length ? t`RAID erases every disk, and ${every(kept.map((d) => d.name))} should keep the files on it.` : n < need ? t`This needs at least ${need} disks.` : level === 10 && n % 2 ? t`This needs an even number of disks.` : undefined,
  }
}

export type Goal = 'space' | 'media' | 'always'

/** Suggestions for a goal, the best one first. Ones that can't work say why. */
export function layouts(disks: Choice[], goal: Goal): Layout[] {
  if (!disks.length) return []
  const erase = disks.filter((d) => !d.mount).map((d) => d.name)
  const merge: Layout = disks.length === 1
    ? { id: 'single', title: t`One disk`, text: t`The disk becomes a folder on the server.`, usable: sum(disks), survives: 0, erase, data: disks, parity: [], why: erase.length ? undefined : t`This disk is already in use as it is. Choose more disks.` }
    : { id: 'merge', title: t`Merged drive`, text: t`One big folder with the space of all disks. If a disk fails, only the files on that disk are lost.`, usable: sum(disks), survives: 0, erase, data: disks, parity: [] }
  const list = goal === 'space' ? [merge]
    : goal === 'media' ? [snapraid(disks, 1), ...(disks.length >= 5 ? [snapraid(disks, 2)] : [])]
    : disks.length === 2 ? [raid(1, disks)] : disks.length === 3 ? [raid(5, disks), raid(1, disks)] : [raid(6, disks), raid(5, disks), raid(10, disks)]
  return list.sort((a, b) => Number(!!a.why) - Number(!!b.why))
}
