// Kinds of files, by the ending of their names: what usually opens them, and their icon.
import { basename } from './format'
import { kindOf } from './media'
import { server } from './state.svelte'
import type { FileEntry } from './types'
import type { IconName } from '../ui/icons'

const TEXT = /\.(txt|md|log|nfo|csv|tsv|srt|vtt|ass|diff|patch|ya?ml|toml|jsonc?|json5|jsonl|ndjson|conf|cfg|cnf|config|ini|inf|env|properties|service|timer|socket|mount|rules|list|repo|desktop|reg|sh|bash|zsh|fish|bat|cmd|ps1|py|pyi|rb|pl|pm|lua|php|js|mjs|cjs|ts|mts|cts|jsx|tsx|vue|svelte|css|scss|sass|less|html?|xhtml|xml|xsl|plist|rss|go|mod|sum|rs|c|h|cc|cpp|cxx|hpp|cs|java|kt|kts|gradle|groovy|swift|dart|r|jl|ex|exs|erl|hs|ml|clj|scala|sql|graphql|proto|tex|bib|rst|adoc|org|nix|tf|hcl|cmake|mk|lock|pem|crt|key|pub|asc|m3u8?|cue|url|ics|vcf|eml|example|sample|template)$/i
const ARCHIVE = /\.(zip|7z|rar|tar|t?gz|t?bz2|tbz|t?xz|zst|tzst|cab|iso|deb|rpm)$/i
export const isArchive = (name: string) => ARCHIVE.test(name)

/** The ending of a name without its dot, or '' for names such as README and .profile. */
export const endingOf = (name: string) => /[^.]\.([^.]+)$/.exec(name)?.[1]!.toLowerCase() ?? ''

/** What a kind of file opens with if the user has chosen nothing else; '' for unknown ones. */
export const usual = (name: string) => (kindOf(name) ? 'preview' : ARCHIVE.test(name) ? 'extract' : TEXT.test(name) ? 'notepad' : '')

/** A shortcut may have a name that tells nothing, such as "a.txt へのショートカット"; then what it leads to does. */
export const nameFor = (e: FileEntry) => (e.link && (e.via || !usual(e.name)) ? basename(e.link) : e.name)

/** The program that opens a file: the one the user chose for its kind, or the usual one; '' for unknown files. */
export function opener(e: FileEntry) {
  const name = nameFor(e), ending = endingOf(name)
  return server.settings?.openWith?.[ending] ?? (usual(name) || (e.text && !ending ? 'notepad' : ''))
}
/** Files that nothing is known about are asked for with Open With. */
export const unknown = (e: FileEntry) => !e.dir && !e.via && !e.gone && !opener(e)

const pictures = { image: 'picture', video: 'film', audio: 'sound', pdf: 'pdf' } as const
const others: Record<string, IconName> = { extract: 'archive', notepad: 'notepad' }
export function iconOf(e: FileEntry): IconName {
  if (e.dir || e.via === 'folder') return 'folder'
  if (e.via === 'web') return 'ie'
  const name = nameFor(e), kind = kindOf(name), by = opener(e)
  return kind ? pictures[kind] : others[usual(name) || by] ?? (by ? 'file' : 'unknown')
}
