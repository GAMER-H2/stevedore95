<script lang="ts">
  // The field for a new message, with help for names, emojis and links to files.
  import { tick } from 'svelte'
  import { post, q } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { composing } from '../../lib/keyboard'
  import { basename } from '../../lib/format'
  import { language, t } from '../../lib/i18n'
  import { scale } from '../../lib/look/scale.svelte'
  import { fileLink } from '../../lib/markdown'
  import { agentColours, chat, emojis, prepare, type Said } from '../../lib/messages.svelte'
  import { open } from '../../lib/windows/wm.svelte'
  import Icon from '../../ui/Icon.svelte'
  import Emoji from './Emoji.svelte'
  import Name from './Name.svelte'
  let { channel, thread, drafts, sent }: { channel: string; thread: number; drafts: Record<string, string>; sent: (m: Said) => void } = $props()
  const key = $derived(`${channel}/${thread}`)
  const text = $derived(drafts[key] ?? '')
  let field = $state<HTMLTextAreaElement>()
  let chooser = $state<HTMLInputElement>()
  let image = $state('')
  let sending = $state(false)
  let grid = $state(false)

  interface Hint { name: string; insert: string; colour?: string; emoji?: boolean }
  let hints = $state<Hint[]>([])
  let pick = $state(0)
  let from = 0 // where the word begins that a hint replaces
  function look() {
    const before = text.slice(0, field!.selectionStart), m = /(?:^|[\s(])([@:])([^@:\n]{0,40})$/.exec(before)
    hints = []
    pick = 0
    if (!m) return
    const typed = m[2]!.toLowerCase()
    from = before.length - typed.length - 1
    if (m[1] === ':') hints = !typed || /\s/.test(typed) ? [] : [...emojis.keys()].filter((e) => e.startsWith(typed)).slice(0, 8).map((e) => ({ name: e, insert: `:${e}: `, emoji: true }))
    else hints = [...chat.people.map((p) => ({ name: p.name, insert: `@${p.name} ` })), ...chat.agents.map((a) => ({ name: a.name, insert: `@${a.name} `, colour: agentColours[a.kind] }))]
      .filter((h) => h.name.toLowerCase().startsWith(typed)).slice(0, 8)
  }
  async function put(insert: string, start: number, end: number) {
    drafts[key] = text.slice(0, start) + insert + text.slice(end)
    hints = []
    await tick()
    field?.focus()
    field?.setSelectionRange(start + insert.length, start + insert.length)
  }
  const take = (h: Hint) => put(h.insert, from, field!.selectionStart)
  const here = () => field?.selectionStart ?? text.length

  function typed(e: Event) {
    // French has a space before each exclamation mark, so there only one at the start of a line counts.
    const at = here(), start = language === 'fr' ? /(^|\n)!$/ : /(^|\s)!$/
    if ((e as InputEvent).data === '!' && start.test(text.slice(0, at))) return link(at - 1, at)
    look()
  }
  function link(start = here(), end = start) {
    open('picker', { ok: () => true, folder: t`Link this folder`, any: true, done: (path: string) => put(fileLink(basename(path), path) + ' ', start, end) }, { title: t`Link a File or Folder` })
  }
  function keys(e: KeyboardEvent) {
    if (composing(e)) return
    if (hints.length) {
      const step = { ArrowDown: 1, ArrowUp: -1 }[e.key]
      if (step) pick = (pick + step + hints.length) % hints.length
      else if (e.key === 'Enter' || e.key === 'Tab') void take(hints[pick]!)
      else if (e.key === 'Escape') hints = []
      else return
      e.stopPropagation()
      return e.preventDefault()
    }
    // On a phone, Enter makes a new line, as there is no other way to get one.
    if (e.key !== 'Enter' || e.shiftKey || scale.touch) return
    e.preventDefault()
    void send()
  }
  async function attach(file?: Blob | null) {
    if (file) await prepare(file).then((s) => (image = s), (e) => showError(e, t`Picture`))
    if (chooser) chooser.value = ''
    field?.focus()
  }
  function paste(e: ClipboardEvent) {
    const file = [...(e.clipboardData?.files ?? [])].find((f) => f.type.startsWith('image/'))
    if (!file) return
    e.preventDefault()
    void attach(file)
  }
  async function send() {
    if (sending || (!text.trim() && !image)) return
    sending = true
    // The field is empty at once, so that the next message can be typed meanwhile.
    const said = text, shown = image, at = key
    drafts[key] = image = ''
    try {
      const m = await post<Said>('/messages/channels/' + q(channel), { text: said, thread, picture: shown ? shown.split(',')[1] : null })
      hints = []
      grid = false
      sent(m)
    } catch (e) {
      drafts[at] = [said, drafts[at]].filter(Boolean).join('\n')
      image ||= shown
      showError(e, t`Messages`)
    }
    sending = false
    await tick()
    field?.focus()
  }
</script>

<form class="col say" onsubmit={(e) => (e.preventDefault(), void send())}>
  {#if hints.length}
    <div class="panel hints" role="listbox">
      {#each hints as h, i (h.insert)}<button type="button" class={['tool', { sel: i === pick }]} role="option" aria-selected={i === pick} onpointerdown={(e) => e.preventDefault()} onclick={() => take(h)}>{#if h.emoji}<span class="small"><Emoji name={h.name} /></span>:{h.name}:{:else}<Name name={'@' + h.name} colour={i === pick ? undefined : h.colour} bot={!!h.colour} />{/if}</button>{/each}
    </div>
  {:else if grid}
    <div class="panel hints grid">{#each emojis.keys() as e (e)}<button type="button" class="tool" title=":{e}:" aria-label=":{e}:" onpointerdown={(ev) => ev.preventDefault()} onclick={() => put(`:${e}: `, here(), field?.selectionEnd ?? here())}><Emoji name={e} /></button>{/each}</div>
  {/if}
  {#if image}<div class="row"><img src={image} alt={t`Picture`} /><button type="button" class="mini" onclick={() => (image = '')}>{t`Remove`}</button></div>{/if}
  <div class="row line">
    <textarea bind:this={field} class="grow readable" rows="2" maxlength="4000" bind:value={() => text, (v) => (drafts[key] = v)} oninput={typed} onkeydown={keys} onpaste={paste} onblur={() => (hints = [])} aria-label={t`Message`} placeholder={thread ? t`Reply in this thread` : t`Message in #${channel}`}></textarea>
    <button class="default" disabled={sending || (!text.trim() && !image)}>{t`Send`}</button>
  </div>
  <div class="row">
    <button type="button" class={['tool', { on: grid }]} title={t`Emojis`} aria-label={t`Emojis`} aria-expanded={grid} onclick={() => ((grid = !grid), field?.focus())}><Emoji name="smiley" /></button>
    <button type="button" class="tool" title={t`Add a picture`} aria-label={t`Add a picture`} onclick={() => chooser?.click()}><Icon name="picture" /></button>
    <button type="button" class="tool" title={t`Link a file or folder`} aria-label={t`Link a file or folder`} onclick={() => link()}><Icon name="folder" /></button>
    <input bind:this={chooser} type="file" accept="image/*" hidden onchange={() => attach(chooser?.files?.[0])} />
  </div>
</form>

<style>
  .say { flex: none; position: relative; gap: 3px; } .line { align-items: stretch; } textarea { min-width: 0; resize: none; } img { max-width: 64px; max-height: 64px; box-shadow: var(--thin); }
  .hints { position: absolute; bottom: 100%; left: 0; z-index: 3; max-width: 100%; max-height: 220px; overflow: auto; padding: 3px; margin-bottom: 2px; }
  .hints > .tool { width: 100%; justify-content: flex-start; } .hints > .sel { background: var(--select); color: var(--select-text); } .small { width: 24px; }
  .hints.grid { display: grid; grid-template-columns: repeat(8, auto); align-items: center; justify-items: center; } .grid > .tool { width: auto; min-width: 24px; min-height: 24px; justify-content: center; padding: 3px; }
</style>
