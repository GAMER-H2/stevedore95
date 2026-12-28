// How large the desktop is drawn. Pixel fonts, lines and icons only look right on whole screen pixels, so the
// browser's zoom and the display's own scale are rounded to a size that fits, and the rest is taken out again.

/** Text sizes that have a font of their own (scripts/fonts/make.py). 11 is the size at 100%. */
export const EMS = [11, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 27]
export const SIZES = [1, 1.25, 1.5, 1.75, 2, 2.5, 3]

export interface Fit {
  /** Screen pixels for each pixel of the design. */
  u: number
  /** The font to use; 11 also serves whole multiples of its size. */
  em: number
}

/** The nearest size that can be drawn sharply. Phones have such small pixels that any size will do. */
export function fit(ratio: number, size: number, touch: boolean): Fit {
  const want = Math.max(1, ratio * size)
  if (touch && want > 2) return { u: want, em: 11 }
  const all = [...EMS.map((e) => e / 11), ...[3, 4, 5, 6, 7, 8, 9, 10]]
  const u = all.reduce((a, b) => (Math.abs(b - want) < Math.abs(a - want) ? b : a))
  return { u, em: u % 1 ? Math.round(u * 11) : 11 }
}

/** Screen pixels for each pixel of a line. The page is laid out in these, so that everything ends up on whole ones. */
export const lineOf = (u: number) => Math.floor(u)

/** Which drawing of an icon to use, and how many screen pixels wide: a whole multiple of it if one comes close. */
export function iconFit(size: number, u: number): { art: 16 | 32; px: number; sharp: boolean } {
  const want = size * u, art = size <= 20 ? 16 : 32
  const near = Math.max(1, Math.round(want / art)) * art
  if (near >= want * 0.72 && near <= want * 1.15) return { art, px: near, sharp: true }
  return { art: 32, px: Math.round(want), sharp: false }
}
