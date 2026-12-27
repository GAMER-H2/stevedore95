// Collects files and whole folders to upload, from a file dialog or a drop.

export interface Upload {
  /** Relative to where it goes, such as "Holiday/day 1/a.jpg". */
  path: string
  /** Missing for a folder. */
  file?: File
}

export const picked = (input: HTMLInputElement): Upload[] => [...(input.files ?? [])].map((file) => ({ path: file.webkitRelativePath || file.name, file }))

/** The browser empties the drop as soon as the event ends, so everything is taken from it before the first await. */
export function dropped(data: DataTransfer): Promise<Upload[]> {
  const items = [...data.items].filter((i) => i.kind === 'file').map((i) => ({ entry: i.webkitGetAsEntry?.(), file: i.getAsFile() }))
  return Promise.all(items.map(({ entry, file }) => (entry ? walk(entry, '') : file ? [{ path: file.name, file }] : []))).then((l) => l.flat())
}

async function walk(entry: FileSystemEntry, dir: string): Promise<Upload[]> {
  const path = dir + entry.name
  if (entry.isFile) return [{ path, file: await new Promise<File>((ok, fail) => (entry as FileSystemFileEntry).file(ok, fail)) }]
  const out: Upload[] = [{ path }]
  const reader = (entry as FileSystemDirectoryEntry).createReader()
  for (;;) {
    // Browsers hand out at most 100 at a time, and an empty list at the end.
    const some = await new Promise<FileSystemEntry[]>((ok, fail) => reader.readEntries(ok, fail))
    if (!some.length) return out
    for (const e of some) out.push(...(await walk(e, path + '/')))
  }
}

/** Every folder that has to exist, parents first. */
export function foldersOf(list: Upload[]): string[] {
  const out = new Set<string>()
  for (const { path, file } of list) {
    const parts = path.split('/')
    if (file) parts.pop()
    parts.forEach((_, i) => out.add(parts.slice(0, i + 1).join('/')))
  }
  return [...out]
}
