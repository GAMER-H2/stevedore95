import { t, tr } from './i18n'
import { session } from './session.svelte'

export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

const KEY = 's95-token'
export const getToken = () => localStorage.getItem(KEY) ?? ''
export const setToken = (token: string) => (token ? localStorage.setItem(KEY, token) : localStorage.removeItem(KEY))

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method,
      headers: { Authorization: 'Bearer ' + getToken(), ...(body !== undefined && { 'Content-Type': 'application/json' }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    session.online = false
    throw new ApiError(t`Can't reach the server.`, 0)
  }
  session.online = true
  const data = await res.json().catch(() => ({ error: t`The server replied with an error (${res.status}).` }))
  if (res.status === 401) session.loggedIn = false
  if (!res.ok) throw new ApiError(data.error ? tr(data.error) : res.statusText, res.status)
  return data as T
}

export const get = <T>(path: string) => api<T>('GET', path)
export const post = <T = unknown>(path: string, body: unknown = {}) => api<T>('POST', path, body)
export const put = <T = unknown>(path: string, body: unknown) => api<T>('PUT', path, body)

export const q = encodeURIComponent

export async function ticket(): Promise<string> {
  return (await post<{ ticket: string }>('/ticket')).ticket
}

export async function download(path: string) {
  const a = document.createElement('a')
  a.href = `/api/files/download?ticket=${await ticket()}&path=${q(path)}`
  a.download = ''
  a.click()
}

/** The API sends pictures as base64 so that requests can carry the login token. */
export function toBlobUrl(base64: string, type: string): string {
  return URL.createObjectURL(new Blob([Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))], { type }))
}

const icons = new Map<string, Promise<string | null>>()
export function appIcon(src: string): Promise<string | null> {
  if (src.startsWith('data:')) return Promise.resolve(src)
  let p = icons.get(src)
  if (!p) {
    p = get<{ data: string }>('/icon?src=' + q(src)).then(
      // <img> never runs scripts, so SVG is safe here.
      (r) => toBlobUrl(r.data, atob(r.data.slice(0, 400 - (400 % 4))).includes('<svg') ? 'image/svg+xml' : 'image/png'),
      (e: ApiError) => {
        if (e.status !== 404) icons.delete(src)
        return null
      },
    )
    icons.set(src, p)
  }
  return p
}
