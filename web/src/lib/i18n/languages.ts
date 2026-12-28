// Which highlighting a file gets. CodeMirror knows most extensions; these are
// the files found on servers that it doesn't.
const extra: [RegExp, string][] = [
  [/^\.env(\..+)?$|\.env$/, 'Properties files'],
  [/^(dockerfile|containerfile)(\..+)?$|\.dockerfile$/, 'Dockerfile'],
  [/^\.(bash|zsh)?(rc|_profile|_aliases|_logout|profile|env)$|^\.profile$|\.(zsh|bats)$|^(makefile|justfile)$|\.mk$/, 'Shell'],
  [/^caddyfile/, 'Nginx'],
  [/\.(service|timer|socket|mount|automount|target|container|network|volume|desktop|cfg|cnf|editorconfig)$|^(fstab|crontab|hosts|sshd_config|ssh_config|\.gitconfig|\.npmrc|\.gitignore|\.dockerignore)$/, 'Properties files'],
  [/\.(jsonc|json5)$/, 'JavaScript'],
  [/\.(svelte|astro)$/, 'Vue'],
  [/\.(svg|plist|xsl|rss)$/, 'XML'],
]
const shebangs: [RegExp, string][] = [[/python/, 'Python'], [/\b(node|deno|bun)\b/, 'JavaScript'], [/perl/, 'Perl'], [/ruby/, 'Ruby'], [/php/, 'PHP'], [/sh\b/, 'Shell']]

/** The language's name, or '' to go by CodeMirror's own list. */
export function special(path: string, text: string): string {
  const name = path.split('/').pop()!.toLowerCase()
  if (/\.conf$/.test(name)) return /nginx|sites-(available|enabled)/i.test(path) || /^\s*(server|location|upstream)\b.*\{/m.test(text) ? 'Nginx' : 'Properties files'
  const found = extra.find(([re]) => re.test(name))
  if (found) return found[1]
  if (!name.includes('.') && text.startsWith('#!')) {
    const line = text.slice(0, text.indexOf('\n') + 1 || 200)
    return shebangs.find(([re]) => re.test(line))?.[1] ?? ''
  }
  return ''
}

/** What one step of indentation looks like in this text: a tab or some spaces. */
export function indentOf(text: string): string {
  const step = /^(\t| {2,8})\S/m.exec(text.slice(0, 100_000))?.[1]
  return step === undefined || step.length === 3 || step.length === 5 || step.length === 7 ? '  ' : step
}

/** Windows files keep their line endings. Anything mixed is left exactly as it is. */
export const lineBreakOf = (text: string) => (text.includes('\r\n') && !/(^|[^\r])\n/.test(text) ? '\r\n' : '\n')
