import { t, tr } from './i18n'
import { getToken } from './api'

const ext = (name: string) => (name.includes('.') ? name.split('.').pop()!.toLowerCase() : '')
const IMAGE = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'svg', 'ico']
const VIDEO = ['mp4', 'm4v', 'webm', 'mov', 'mkv', 'ogv', 'avi']
const AUDIO = ['mp3', 'flac', 'wav', 'ogg', 'oga', 'opus', 'm4a', 'm4b', 'aac', 'weba']
/** What Preview shows a file as; '' if it doesn't. */
export function kindOf(name: string): 'image' | 'video' | 'audio' | 'pdf' | '' {
  const e = ext(name)
  return IMAGE.includes(e) ? 'image' : VIDEO.includes(e) ? 'video' : AUDIO.includes(e) ? 'audio' : e === 'pdf' ? 'pdf' : ''
}
export const isVideo = (name: string) => ['mp4', 'm4v', 'webm'].includes(ext(name))
/** What the server accepts as a system sound. */
export const canBeSound = (name: string) => AUDIO.includes(ext(name)) && ext(name) !== 'm4b'
/** What the server accepts as a wallpaper. */
export const canBeWallpaper = (name: string) => isVideo(name) || ['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'svg'].includes(ext(name))

/** Sends a file as the request body. XMLHttpRequest, because fetch can't report upload progress. */
export function sendFile<T = unknown>(path: string, file: File, progress: (sent: number) => void): Promise<T> {
  return new Promise((done, fail) => {
    const x = new XMLHttpRequest()
    x.open('POST', '/api' + path)
    x.setRequestHeader('Authorization', 'Bearer ' + getToken())
    x.upload.onprogress = (e) => progress(e.loaded)
    x.onload = () => {
      let r: { error?: string } = {}
      try {
        r = JSON.parse(x.responseText)
      } catch {}
      if (x.status === 200) done(r as T)
      else fail(new Error(r.error ? tr(r.error) : t`error ${x.status}`))
    }
    x.onerror = () => fail(new Error(t`the connection was lost`))
    x.send(file)
  })
}
