<script lang="ts">
  // The picture of a user, with buttons to change it.
  import { t, tr } from '../../lib/i18n'
  import { api, getToken, q, ticket } from '../../lib/api'
  import { showError } from '../../lib/dialogs.svelte'
  import { kindOf } from '../../lib/media'
  import { isAdmin, session } from '../../lib/session.svelte'
  import type { User } from '../../lib/types'
  import { open } from '../../lib/windows/wm.svelte'
  import Face from '../../ui/Face.svelte'
  let { user, done }: { user: User; done?: (u: User) => void } = $props()
  let input = $state<HTMLInputElement>()
  let busy = $state(false)
  const SIDE = 128

  /** Browsers don't agree on how large a drawing is that doesn't say so itself. */
  async function sized(from: Blob): Promise<Blob> {
    if (from.type !== 'image/svg+xml') return from
    const svg = new DOMParser().parseFromString(await from.text(), 'image/svg+xml').documentElement
    const [, , w = 0, h = 0] = (svg.getAttribute('viewBox') ?? '').trim().split(/[\s,]+/).map(Number)
    if (svg.localName !== 'svg' || !(w > 0 && h > 0)) return from
    const by = (SIDE * 2) / Math.min(w, h)
    svg.setAttribute('width', String(w * by))
    svg.setAttribute('height', String(h * by))
    return new Blob([new XMLSerializer().serializeToString(svg)], { type: from.type })
  }
  /** A square from the middle, small. The browser can read many more formats than the server. */
  async function small(from: Blob): Promise<Blob> {
    const url = URL.createObjectURL(await sized(from))
    try {
      const img = new Image()
      img.src = url
      await img.decode().catch(() => Promise.reject(new Error(t`This file can't be shown as a picture.`)))
      // Drawings without a size of their own fill the square.
      const w = img.naturalWidth || SIDE, h = img.naturalHeight || SIDE, side = Math.min(w, h)
      const c = Object.assign(document.createElement('canvas'), { width: SIDE, height: SIDE }), g = c.getContext('2d')!
      g.imageSmoothingQuality = 'high'
      // Pixel art stays sharp.
      if (side < SIDE) g.imageSmoothingEnabled = false
      g.drawImage(img, (w - side) / 2, (h - side) / 2, side, side, 0, 0, SIDE, SIDE)
      return await new Promise((ok, no) => c.toBlob((b) => (b ? ok(b) : no(new Error(t`This file can't be shown as a picture.`))), 'image/png'))
    } finally {
      URL.revokeObjectURL(url)
    }
  }
  function changed(u: User) {
    if (u.id === session.user?.id) session.user = u
    done?.(u)
  }
  async function run(fn: () => Promise<User>) {
    busy = true
    try {
      changed(await fn())
    } catch (e) {
      showError(e, t`Picture`)
    }
    busy = false
  }
  const use = (get: () => Promise<Blob>) => run(async () => {
    const res = await fetch(`/api/users/${q(user.id)}/picture`, { method: 'PUT', headers: { Authorization: 'Bearer ' + getToken() }, body: await small(await get()) })
    if (!res.ok) throw new Error(tr(((await res.json().catch(() => ({}))) as { error?: string }).error ?? res.statusText))
    return (await res.json()) as User
  })
  const remove = () => run(() => api<User>('DELETE', `/users/${q(user.id)}/picture`))
  const fromServer = () => open('picker', { ok: (n: string) => kindOf(n) === 'image', done: (path: string) => use(async () => {
    const res = await fetch(`/api/files/download?ticket=${await ticket()}&path=${q(path)}`)
    if (!res.ok) throw new Error(t`This file can't be shown as a picture.`)
    // An SVG is only drawn if the browser knows that it is one.
    return new Blob([await res.arrayBuffer()], { type: /\.svg$/i.test(path) ? 'image/svg+xml' : '' })
  }) }, { title: t`Choose a Picture` })
</script>

<div class="row wrap">
  <span class="frame sunken"><Face {user} size={48} /></span>
  <button type="button" disabled={busy} onclick={() => input?.click()}>{t`Upload...`}</button>
  {#if isAdmin() || session.user?.folders.length}<button type="button" disabled={busy} onclick={fromServer}>{t`From server...`}</button>{/if}
  <button type="button" disabled={busy || !user.picture} onclick={remove}>{t`Remove`}</button>
  <input bind:this={input} type="file" hidden accept="image/*" onchange={(e) => {
    const f = e.currentTarget.files?.[0]
    e.currentTarget.value = ''
    if (f) use(async () => f)
  }} />
</div>

<style>
  .frame { display: grid; place-items: center; width: 56px; height: 56px; margin-right: 4px; flex: none; }
</style>
