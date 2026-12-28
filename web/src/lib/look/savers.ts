// Screen saver effects. Each one draws on a transparent canvas, so the wallpaper shows through.
import { t } from '../i18n'
type Ctx = CanvasRenderingContext2D
/** Sets an effect up for a size and returns the function that moves it on by dt seconds and draws it. */
type Effect = (c: Ctx, w: number, h: number) => (dt: number) => void

const rnd = (a: number, b: number) => a + Math.random() * (b - a)
const pick = <T>(l: readonly T[]) => l[Math.floor(Math.random() * l.length)]!
const count = (w: number, h: number, each: number, lo: number, hi: number) => Math.round(Math.max(lo, Math.min(hi, (w * h) / each)))

function sprite(w: number, h: number, draw: (c: Ctx) => void): HTMLCanvasElement {
  const s = document.createElement('canvas')
  s.width = Math.ceil(w)
  s.height = Math.ceil(h)
  draw(s.getContext('2d')!)
  return s
}

const bubble = (r: number) => sprite(r * 2, r * 2, (c) => {
  const disc = (fill: string | CanvasGradient) => {
    c.fillStyle = fill
    c.beginPath()
    c.arc(r, r, r - 1, 0, 7)
    c.fill()
  }
  const film = c.createRadialGradient(r, r, r * 0.55, r, r, r)
  film.addColorStop(0, '#ffffff08')
  film.addColorStop(0.8, '#ffffff30')
  film.addColorStop(1, '#ffffffb0')
  disc(film)
  const hue = rnd(0, 360)
  const sheen = c.createLinearGradient(0, 0, r * 2, r * 2)
  for (let i = 0; i <= 4; i++) sheen.addColorStop(i / 4, `hsl(${hue + i * 75} 100% 70% / .28)`)
  c.globalCompositeOperation = 'source-atop'
  disc(sheen)
  c.globalCompositeOperation = 'source-over'
  c.fillStyle = '#ffffffc0'
  c.beginPath()
  c.ellipse(r * 0.62, r * 0.5, r * 0.24, r * 0.13, -0.7, 0, 7)
  c.fill()
  c.beginPath()
  c.arc(r * 1.42, r * 1.5, r * 0.07, 0, 7)
  c.fill()
})

const bubbles: Effect = (c, w, h) => {
  const list = Array.from({ length: count(w, h, 80000, 5, 26) }, () => {
    const r = Math.round(Math.min(rnd(22, 72), w / 5, h / 5)), a = rnd(0, 7), v = rnd(35, 95)
    return { r, x: rnd(r, w - r), y: rnd(r, h - r), vx: Math.cos(a) * v, vy: Math.sin(a) * v, img: bubble(r) }
  })
  return (dt) => {
    for (const b of list) {
      b.x += b.vx * dt
      b.y += b.vy * dt
      if ((b.x < b.r && b.vx < 0) || (b.x > w - b.r && b.vx > 0)) b.vx *= -1
      if ((b.y < b.r && b.vy < 0) || (b.y > h - b.r && b.vy > 0)) b.vy *= -1
    }
    for (const [i, a] of list.entries()) for (const b of list.slice(i + 1)) {
      const dx = b.x - a.x, dy = b.y - a.y, d = Math.hypot(dx, dy) || 1
      if (d >= a.r + b.r) continue
      const nx = dx / d, ny = dy / d, closing = (a.vx - b.vx) * nx + (a.vy - b.vy) * ny
      if (closing <= 0) continue
      // Bounce off each other; bigger bubbles are heavier.
      const ma = a.r ** 2, mb = b.r ** 2, push = (2 * closing) / (ma + mb)
      a.vx -= push * mb * nx
      a.vy -= push * mb * ny
      b.vx += push * ma * nx
      b.vy += push * ma * ny
    }
    c.clearRect(0, 0, w, h)
    for (const b of list) c.drawImage(b.img, Math.round(b.x - b.r), Math.round(b.y - b.r))
  }
}

const dvd: Effect = (c, w, h) => {
  const lw = Math.round(Math.max(90, Math.min(230, w / 6))), lh = Math.round(lw * 0.56)
  const colours = ['#ff3b30', '#ff9500', '#ffee00', '#34e04a', '#00d8ff', '#3b6cff', '#b04cff', '#ff4fc3', '#ffffff']
  let colour = pick(colours), x = rnd(0, w - lw), y = rnd(0, h - lh)
  const speed = Math.max(70, w / 11)
  let vx = pick([-1, 1]) * speed, vy = pick([-1, 1]) * speed * 0.8
  const logo = (fill: string) => sprite(lw, lh, (s) => {
    s.scale(lw / 200, lh / 112)
    s.fillStyle = fill
    s.save()
    s.transform(1, 0, -0.2, 1, 14, 0)
    s.font = '900 82px "Arial Black", Arial, "Liberation Sans", sans-serif'
    s.textBaseline = 'alphabetic'
    const t = s.measureText('DVD').width
    s.scale(172 / t, 1)
    s.fillText('DVD', 4, 64)
    s.restore()
    s.beginPath()
    s.ellipse(100, 91, 96, 19, 0, 0, 7)
    s.fill()
    s.globalCompositeOperation = 'destination-out'
    s.font = '900 20px "Arial Black", Arial, "Liberation Sans", sans-serif'
    s.textAlign = 'center'
    s.letterSpacing = '9px'
    s.fillText('VIDEO', 104, 98)
  })
  let img = logo(colour)
  return (dt) => {
    x += vx * dt
    y += vy * dt
    let hit = false
    if ((x < 0 && vx < 0) || (x > w - lw && vx > 0)) ((vx *= -1), (hit = true))
    if ((y < 0 && vy < 0) || (y > h - lh && vy > 0)) ((vy *= -1), (hit = true))
    if (hit) {
      colour = pick(colours.filter((k) => k !== colour))
      img = logo(colour)
    }
    c.clearRect(0, 0, w, h)
    c.drawImage(img, Math.round(x), Math.round(y))
  }
}

const stars: Effect = (c, w, h) => {
  const size = Math.max(w, h)
  const fresh = (z = 1) => ({ x: rnd(-1, 1), y: rnd(-1, 1), z })
  const list = Array.from({ length: count(w, h, 4500, 80, 420) }, () => fresh(rnd(0.05, 1)))
  return (dt) => {
    c.clearRect(0, 0, w, h)
    for (const [i, s] of list.entries()) {
      s.z -= dt * 0.16
      const x = w / 2 + (s.x / s.z) * size * 0.28, y = h / 2 + (s.y / s.z) * size * 0.28
      if (s.z < 0.02 || x < 0 || x > w || y < 0 || y > h) {
        list[i] = fresh()
        continue
      }
      const near = 1 - s.z, d = near > 0.85 ? 5 : near > 0.65 ? 4 : near > 0.35 ? 3 : 2
      c.fillStyle = near > 0.45 ? '#fff' : near > 0.2 ? '#d8d8d8' : '#b0b0b0'
      c.fillRect(Math.round(x), Math.round(y), d, d)
    }
  }
}

const poly = (c: Ctx, fill: string, ...p: number[]) => {
  c.fillStyle = fill
  c.strokeStyle = '#000'
  c.beginPath()
  for (let i = 0; i < p.length; i += 2) c.lineTo(p[i]!, p[i + 1]!)
  c.closePath()
  c.fill()
  c.stroke()
}
/** A chrome toaster flying to the lower left. wing goes from -1 (down) to 1 (up). */
const toaster = (wing: number) => sprite(96, 90, (c) => {
  c.lineWidth = 2
  c.lineJoin = 'round'
  const flap = (x: number, y: number, k: number) => {
    const t = y - wing * 30 * k
    poly(c, '#fff', x, y, x + 6 * k, t - 6 * k, x + 20 * k, t - 9 * k, x + 34 * k, t - 2 * k, x + 28 * k, t + 6 * k, x + 24 * k, y + 5 * k)
    c.strokeStyle = '#a0a0a0'
    for (const f of [0.35, 0.65]) {
      c.beginPath()
      c.moveTo(x + 24 * k * f, y + 2 * k)
      c.lineTo(x + 34 * k * f + 3, t - 2 * k)
      c.stroke()
    }
  }
  flap(50, 34, 0.85) // the far wing
  poly(c, '#e4e4e4', 12, 42, 30, 32, 74, 38, 56, 49) // top
  poly(c, '#303030', 24, 41, 32, 37, 62, 41, 54, 45)
  poly(c, '#c0c0c0', 12, 42, 56, 49, 56, 78, 12, 70) // long side
  poly(c, '#808080', 56, 49, 74, 38, 74, 66, 56, 78) // end
  c.fillStyle = '#fff'
  c.fillRect(16, 47, 3, 21)
  poly(c, '#000', 64, 52, 69, 49, 69, 53, 64, 56)
  flap(34, 54, 1) // the near wing
})
const toast = () => sprite(48, 44, (c) => {
  c.lineWidth = 2
  c.lineJoin = 'round'
  poly(c, '#8a5a20', 6, 18, 28, 6, 44, 14, 44, 24, 22, 38, 6, 28)
  poly(c, '#e0a850', 6, 18, 28, 6, 44, 14, 22, 28)
  poly(c, '#f0c880', 13, 18, 28, 10, 37, 14, 22, 23)
})

const toasters: Effect = (c, w, h) => {
  const frames = [1, 0.5, 0, -0.5, -0.8, -0.5, 0, 0.5].map(toaster), slice = toast()
  const all = count(w, h, 85000, 6, 24)
  const fresh = (first = false) => {
    const bread = Math.random() < 0.3, v = rnd(60, 130)
    // They come in from the top and right edges, off screen.
    const along = rnd(0, w + h)
    return { bread, v, t: rnd(0, 8), x: first ? rnd(0, w) : along < w ? along : w + 10, y: first ? rnd(0, h) : along < w ? -90 : along - w - 90 }
  }
  const list = Array.from({ length: all }, () => fresh(true)).sort((a, b) => a.v - b.v)
  return (dt) => {
    c.clearRect(0, 0, w, h)
    for (const [i, t] of list.entries()) {
      t.x -= t.v * dt
      t.y += t.v * 0.55 * dt
      t.t += dt * 12
      if (t.x < -96 || t.y > h) list[i] = fresh()
      else c.drawImage(t.bread ? slice : frames[Math.floor(t.t) % 8]!, Math.round(t.x), Math.round(t.y))
    }
  }
}

const mystify: Effect = (c, w, h) => {
  const shapes = [0, 160].map((hue) => ({
    hue, trail: [] as number[][], wait: 0,
    at: Array.from({ length: 4 }, () => ({ x: rnd(0, w), y: rnd(0, h), vx: pick([-1, 1]) * rnd(70, 190), vy: pick([-1, 1]) * rnd(70, 190) })),
  }))
  return (dt) => {
    c.clearRect(0, 0, w, h)
    c.lineWidth = 1.5
    for (const s of shapes) {
      s.hue += dt * 14
      for (const p of s.at) {
        p.x += p.vx * dt
        p.y += p.vy * dt
        if ((p.x < 0 && p.vx < 0) || (p.x > w && p.vx > 0)) p.vx = -Math.sign(p.vx) * rnd(70, 190)
        if ((p.y < 0 && p.vy < 0) || (p.y > h && p.vy > 0)) p.vy = -Math.sign(p.vy) * rnd(70, 190)
      }
      s.wait -= dt
      if (s.wait <= 0) {
        s.wait = 0.07
        s.trail.push(s.at.flatMap((p) => [p.x, p.y]))
        if (s.trail.length > 9) s.trail.shift()
      }
      for (const [i, p] of s.trail.entries()) {
        c.strokeStyle = `hsl(${s.hue + i * 4} 100% 60% / ${(i + 2) / 10})`
        c.beginPath()
        for (let j = 0; j < p.length; j += 2) c.lineTo(p[j]!, p[j + 1]!)
        c.closePath()
        c.stroke()
      }
    }
  }
}

const pipes: Effect = (c, w, h) => {
  // A grid seen at an angle: right, down, and away along the diagonal.
  const S = Math.max(34, Math.min(56, w / 26)), R = S * 0.27, DEPTH = 6
  const nx = Math.ceil(w / S) + 1, ny = Math.ceil(h / S) + 1
  const dirs = [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]] as const
  const at = (x: number, y: number, z: number) => [(x - 0.5 + z * 0.42) * S, (y + 0.5 - z * 0.42) * S] as const
  let used = new Set<string>(), left = 0, fade = 0, wait = 0
  let runs: { p: [number, number, number]; d: number; hue: number }[] = []
  const free = (x: number, y: number, z: number) => x >= -2 && y >= 0 && z >= 0 && x < nx && y < ny + 2 && z < DEPTH && !used.has(`${x},${y},${z}`)
  const start = () => {
    const p: [number, number, number] = [Math.floor(rnd(0, nx)), Math.floor(rnd(0, ny)), Math.floor(rnd(0, DEPTH))]
    used.add(p.join())
    return { p, d: Math.floor(rnd(0, 6)), hue: rnd(0, 360) }
  }
  const reset = () => {
    c.globalAlpha = 1
    c.clearRect(0, 0, w, h)
    used = new Set()
    runs = [start(), start(), start()]
    left = Math.round((nx * ny * DEPTH) / 7)
    fade = 0
  }
  const ball = (x: number, y: number, r: number, hue: number) => {
    const g = c.createRadialGradient(x - r * 0.35, y - r * 0.4, r * 0.1, x, y, r)
    g.addColorStop(0, `hsl(${hue} 100% 92%)`)
    g.addColorStop(0.45, `hsl(${hue} 85% 52%)`)
    g.addColorStop(1, `hsl(${hue} 90% 18%)`)
    c.fillStyle = g
    c.beginPath()
    c.arc(x, y, r, 0, 7)
    c.fill()
  }
  const tube = (a: readonly [number, number], b: readonly [number, number], hue: number) => {
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]), px = (-(b[1] - a[1]) / len) * R, py = ((b[0] - a[0]) / len) * R
    // Light always comes from the upper left.
    const k = px + py > 0 ? -1 : 1
    const g = c.createLinearGradient(a[0] + px * k, a[1] + py * k, a[0] - px * k, a[1] - py * k)
    g.addColorStop(0, `hsl(${hue} 90% 30%)`)
    g.addColorStop(0.3, `hsl(${hue} 100% 86%)`)
    g.addColorStop(0.55, `hsl(${hue} 85% 50%)`)
    g.addColorStop(1, `hsl(${hue} 90% 16%)`)
    c.strokeStyle = g
    c.lineWidth = R * 2
    c.beginPath()
    c.moveTo(...a)
    c.lineTo(...b)
    c.stroke()
  }
  reset()
  return (dt) => {
    if (left <= 0) {
      fade += dt
      if (fade > 6) reset()
      else if (fade > 4) {
        c.globalCompositeOperation = 'destination-out'
        c.fillStyle = `rgb(0 0 0 / ${Math.min(1, dt * 3)})`
        c.fillRect(0, 0, w, h)
        c.globalCompositeOperation = 'source-over'
      }
      return
    }
    wait -= dt
    if (wait > 0) return
    wait = 0.045
    for (const [i, r] of runs.entries()) {
      const ways = dirs.map((_, d) => d).filter((d) => free(r.p[0] + dirs[d]![0], r.p[1] + dirs[d]![1], r.p[2] + dirs[d]![2]))
      left--
      if (!ways.length || Math.random() < 0.012) {
        ball(...at(...r.p), R * 1.55, r.hue)
        runs[i] = start()
        ball(...at(...runs[i]!.p), R * 1.55, runs[i]!.hue)
        continue
      }
      const d = ways.includes(r.d) && Math.random() < 0.72 ? r.d : pick(ways)
      const from = at(...r.p)
      const to: [number, number, number] = [r.p[0] + dirs[d]![0], r.p[1] + dirs[d]![1], r.p[2] + dirs[d]![2]]
      used.add(to.join())
      tube(from, at(...to), r.hue)
      if (d !== r.d) ball(...from, R * 1.3, r.hue)
      r.p = to
      r.d = d
    }
  }
}

const effects: Record<string, Effect> = { bubbles, dvd, stars, toasters, mystify, pipes }
export const saverNames: [string, string][] = [
  ['none', t`(None)`], ['bubbles', t`Bouncing Bubbles`], ['dvd', t`DVD Logo`], ['stars', t`Starfield`], ['toasters', t`Flying Toasters`], ['mystify', 'Mystify'], ['pipes', t`Pipes`],
]

/** Plays an effect until the returned function is called. 30 frames a second is plenty and easy on laptops. */
export function play(canvas: HTMLCanvasElement, name: string, w: number, h: number): () => void {
  const effect = effects[name]
  if (!effect || w < 50 || h < 50) return () => {}
  canvas.width = w
  canvas.height = h
  const step = effect(canvas.getContext('2d')!, w, h)
  let last = 0, id = 0
  const frame = (t: number) => {
    id = requestAnimationFrame(frame)
    if (last && t - last < 30) return
    step(last ? Math.min(0.1, (t - last) / 1000) : 0.016)
    last = t
  }
  id = requestAnimationFrame(frame)
  return () => cancelAnimationFrame(id)
}
