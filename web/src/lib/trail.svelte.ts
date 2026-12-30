// The pages that the window of a Docker app went through. The page tells where it is, see internal/appview/history.js.
export interface Said { stevedore95: 'here' | 'instead'; url: string; /** '' if the browser has no name for its entry, or not yet. */ key: string; /** A number that each page makes up. */ page: number }
interface Stop { url: string; /** The browser's name for its entry; '' if it has none any more. */ key: string; /** The one before, in case the browser goes there after all. */ old?: string }

export class Trail {
  #stops = $state.raw<Stop[]>([])
  #at = $state(0)
  #page = 0
  #loads = 0 // since a page said something for the first time
  #away = $state(false) // at another site, which says nothing
  #goal = 0
  #returns = false
  #going = false
  #placed = false // in the place of another page
  #again = false // was told so twice
  #sent = 0 // when, until the page is there
  #more = 0 // steps to go after that
  constructor(readonly frame: () => Window | null | undefined) {}
  #send(to: Stop, now: string) {
    this.frame()?.postMessage({ stevedore95: 'go', key: to.key, url: to.url }, new URL(now).origin)
  }
  /** Whether there is something that way. */
  readonly back = $derived(this.#at > 0 || this.#away)
  readonly forward = $derived(!this.#away && this.#at < this.#stops.length - 1)

  heard({ stevedore95: what, url, key, page }: Said) {
    /** The page is at that stop. */
    const arrive = (at: number) => {
      const has = (k?: string) => !!key && k === key
      this.#stops = this.#stops.map((s, i) => (i === at ? { url, key: key || s.key, old: !key || has(s.key) ? s.old : s.key } : { ...s, key: has(s.key) ? '' : s.key, old: has(s.old) ? '' : s.old }))
      this.#at = at
    }
    // The page to go to takes the place of this one, and with it its key.
    if (what === 'instead') return void (arrive(this.#goal), (this.#placed = true))
    const goal = this.#stops[this.#goal], now = this.#stops[this.#at], fresh = page !== this.#page
    if (fresh) this.#loads = 0
    this.#page = page
    this.#away = false
    if (!fresh && now?.url === url && (!key || key === now.key)) return // it says some things twice
    if (this.#going && !this.#placed && key && goal && goal.url !== url && (goal.key === key || goal.old === key)) {
      // Firefox sometimes shows what was there before another page took its place.
      if (!this.#again) this.#send({ ...goal, key: '' }, url)
      this.#again = true
      return
    }
    let known = key ? this.#stops.findIndex((s) => s.key === key) : -1
    if (known < 0 && key) known = this.#stops.findIndex((s) => s.old === key)
    if (this.#going && goal?.url === url) arrive(this.#goal) // whatever its key: it may be in the place of another
    else if (known >= 0) arrive(known)
    else if (now && (this.#returns || (now.url === url && (!key || !now.key)) || (!key && !fresh))) arrive(this.#at)
    else {
      this.#stops = [...this.#stops.slice(0, this.#at + 1), { url, key }]
      this.#at = this.#stops.length - 1
    }
    this.#going = this.#returns = false
    this.#sent = 0
    if (this.#more) this.#move(this.#more)
  }
  /** The frame has loaded a page. */
  loaded() {
    if (++this.#loads > 1) setTimeout(() => (this.#away = this.#loads > 1), 300) // what it says may come a little later
  }
  go(back: boolean) {
    if (!(back ? this.back : this.forward)) return
    if (this.#away) {
      this.#returns = true
      return this.frame()?.location.replace(this.#stops[this.#at]!.url)
    }
    const by = back ? -1 : 1
    // A page that is just leaving wouldn't hear it, so the next one is told.
    if (Date.now() - this.#sent < 4000) this.#more += by
    else this.#move(by)
  }
  #move(by: number) {
    this.#more = 0
    this.#goal = Math.max(0, Math.min(this.#stops.length - 1, this.#at + by))
    if (this.#goal === this.#at) return
    this.#going = true
    this.#placed = this.#again = false
    this.#sent = Date.now()
    this.#send(this.#stops[this.#goal]!, this.#stops[this.#at]!.url)
  }
  clear() {
    this.#stops = []
    this.#at = this.#sent = this.#more = 0
    this.#going = false
    this.#page = this.#loads = 0
    this.#away = this.#returns = false
  }
}
