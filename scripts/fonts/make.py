#!/usr/bin/env python3
"""Draws the pixel fonts of the desktop: one per text size, so that every letter sits on whole screen pixels.

    pip install fonttools brotli freetype-py
    python3 scripts/fonts/make.py /usr/share/fonts/truetype/liberation

At its own size, 11 pixels, the interface uses "MS Sans Serif" by lou, with the missing characters added here. For
the sizes in between, where a bitmap font can't be enlarged cleanly, letters are drawn from Liberation Sans without
smoothing, much like the "Large Fonts" of Windows 95. Every size has a fixed-width companion for text and terminals.
"""
import io, os, sys, unicodedata
import freetype as ft
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont, newTable

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, '../../web/src/ui/fonts')
PIXEL = 100  # font units
SIZES = [13, 14, 15, 16, 17, 18, 19, 20, 21, 27]  # besides 11; see web/src/lib/look/scale.ts

ASCII = [chr(c) for c in range(32, 127)]
LATIN = [chr(c) for c in range(0xA0, 0x180)]
SIGNS = list('–—‘’‚“”„†‡•…‹›€™←↑→↓−≈≠≤≥◼')
BOXES = [chr(c) for c in range(0x2500, 0x25A0)]
BRAILLE = [chr(c) for c in range(0x2800, 0x2900)]

# A glyph is (set of pixels, width). Row 0 is just above the baseline, and rows count upwards.


def art(text, base=0, x0=0):
    rows = text.split('/')
    return {(x0 + x, base + len(rows) - 1 - y) for y, r in enumerate(rows) for x, c in enumerate(r) if c == '#'}


def drawn(text, base=0):
    return art(text, base), max(map(len, text.split('/'))) + 1


class Face:
    def __init__(self, path, size):
        if path.endswith('.woff2'):
            t = TTFont(path)
            t.flavor = None
            path = io.BytesIO()
            t.save(path)
            path.seek(0)
        self.f = ft.Face(path)
        self.f.set_pixel_sizes(0, size)

    def get(self, ch):
        if not self.f.get_char_index(ch):
            return None
        self.f.load_char(ch, ft.FT_LOAD_RENDER | ft.FT_LOAD_TARGET_MONO)
        s, b = self.f.glyph, self.f.glyph.bitmap
        return {(s.bitmap_left + x, s.bitmap_top - 1 - y) for y in range(b.rows) for x in range(b.width)
                if b.buffer[y * b.pitch + x // 8] >> (7 - x % 8) & 1}, s.advance.x >> 6


SMALL = {
    '<': drawn('...#/..#./.#../#.../.#../..#./...#', 0), '>': drawn('#.../.#../..#./...#/..#./.#../#...', 0),
    '|': drawn('/'.join('#' * 12), -2), '`': drawn('#./.#', 7), '°': drawn('.##./#..#/#..#/.##.', 5),
    '£': drawn('..##./.#..#/.#.../.#.../###../.#.../.#.../.#..#/#.##.', 0), '€': drawn('..###/.#.../#..../####./#..../####./#..../.#.../..###', 0),
    '•': drawn('.##./####/####/.##.', 2), '·': drawn('#', 3), '…': drawn('#..#..#', 0), '×': drawn('#...#/.#.#./..#../.#.#./#...#', 1),
    '÷': drawn('..#../...../#####/...../..#..', 1), '−': drawn('#####', 3), '±': drawn('..#../..#../#####/..#../..#../...../#####', 0),
    '←': drawn('..#..../.#...../#######/.#...../..#....', 1), '→': drawn('....#../.....#./#######/.....#./....#..', 1),
    '↑': drawn('..#../.###./#.#.#/..#../..#../..#../..#..', 0), '↓': drawn('..#../..#../..#../..#../#.#.#/.###./..#..', 0),
    'ı': drawn('/'.join('#' * 6), 0),
}
MARKS = {'\u0301': '.#/#.', '\u0300': '#./.#', '\u0302': '.#./#.#', '\u030c': '#.#/.#.', '\u0308': '#.#', '\u0303': '.#.#/#.#.', '\u030a': '.#./#.#/.#.', '\u0304': '###', '\u0307': '#', '\u0306': '#.#/.#.', '\u030b': '.#.#/#.#.'}
BELOW = {'\u0327': '.#/#.', '\u0328': '#./.#'}

# Letters that need another shape to fill, or fit in, a cell of 7 pixels.
CELL = {
    'K': '#...#/#..#./#.#../##.../##.../#.#../#..#./#..#./#...#',
    'N': '#...#/##..#/##..#/#.#.#/#.#.#/#..##/#..##/#...#/#...#',
    'A': '..#../..#../.#.#./.#.#./.#.#./#####/#...#/#...#/#...#', 'M': '#...#/##.##/##.##/#.#.#/#.#.#/#.#.#/#...#/#...#/#...#',
    'V': '#...#/#...#/#...#/#...#/.#.#./.#.#./.#.#./..#../..#..', 'W': '#...#/#...#/#...#/#.#.#/#.#.#/#.#.#/##.##/##.##/#...#',
    'X': '#...#/#...#/.#.#./.#.#./..#../.#.#./.#.#./#...#/#...#', 'Y': '#...#/#...#/#...#/.#.#./.#.#./..#../..#../..#../..#..',
    'Z': '#####/....#/...#./...#./..#../.#.../.#.../#..../#####', 'I': '.###./..#../..#../..#../..#../..#../..#../..#../.###.',
    'T': '#####/..#../..#../..#../..#../..#../..#../..#../..#..', 'm': '##.#./#.#.#/#.#.#/#.#.#/#.#.#/#.#.#', 'w': '#...#/#...#/#.#.#/#.#.#/#.#.#/.#.#.',
    'i': '..#../...../...../.##../..#../..#../..#../..#../.###.', 'l': '.##../..#../..#../..#../..#../..#../..#../..#../.###.',
    'r': '#.##./##..#/#..../#..../#..../#....', '1': '..#../.##../#.#../..#../..#../..#../..#../..#../#####', '0': '.###./#...#/#..##/#..##/#.#.#/##..#/##..#/#...#/.###.',
    '@': '.####./#....#/#..###/#.#..#/#.#..#/#.#..#/#..###/#...../.####.', '%': '.#...#/#.#.#./#.#.#./.#.#../...#../..#.#./.#.#.#/.#.#.#/#...#.',
    '#': '.#..#./.#..#./######/.#..#./.#..#./.#..#./######/.#..#./.#..#.', '&': '.##.../#..#../#..#../.##.../.##.../#..#.#/#...#./#...#./.###.#',
    'v': '#...#/#...#/.#.#./.#.#./..#../..#..', '~': '.##..#/#..##.', '—': '#######', '…': '#.#.#',
}
CELL_LOW = {'j': '...#./...../...../..##./...#./...#./...#./...#./...#./#..#./.##..'}
CELL_BASE = {'~': 3, '—': 3}


def bold(g):
    return g[0] | {(x + 1, y) for x, y in g[0]}, g[1] + 1


def accented(ch, get):
    """An accented letter from its parts, or None."""
    parts = unicodedata.normalize('NFD', ch)
    if len(parts) != 2 or parts[1] not in MARKS | BELOW:
        return None
    g = get('ı' if parts[0] == 'i' and parts[1] in MARKS else parts[0])
    if not g or not g[0]:
        return None
    pix, w = g
    xs = [x for x, _ in pix]
    mark = art((MARKS | BELOW)[parts[1]])
    mw = max(x for x, _ in mark) + 1
    x = (min(xs) + max(xs) + 1 - mw + 1) // 2
    if parts[1] in BELOW:
        y = -2
    else:
        y = max(y for _, y in pix) + 2
        if parts[0] in 'bdfhklt':
            y -= 1
    if w > 3:
        x = max(0, x)
    return pix | {(x + a, y + b) for a, b in mark}, w


def small(lib):
    """The 11 pixel fonts: regular and bold."""
    reg, big = Face(HERE + '/ms_sans_serif.woff2', 11), Face(HERE + '/ms_sans_serif_bold.woff2', 11)
    spare = Face(lib + '/LiberationSans-Regular.ttf', 12)

    def get(c):
        return SMALL.get(c) or reg.get(c) or accented(c, get) or spare.get(c)

    def getb(c):
        return big.get(c) or accented(c, getb) or bold(get(c))
    return get, getb


def small_mono(get):
    def cell(c):
        if c in CELL_LOW:
            pix = art(CELL_LOW[c], -2)
        elif c in CELL:
            pix = art(CELL[c], CELL_BASE.get(c, 0))
        elif c == 'ı':
            pix = {p for p in cell('i')[0] if p[1] < 6}
        else:
            a = accented(c, cell)
            if a:
                return a[0], 7
            g = get(c)
            if not g:
                return None
            pix = g[0]
            if pix:
                left, right = min(x for x, _ in pix), max(x for x, _ in pix)
                if right - left > 6:
                    return None
                if c in 'CDGHOPQRU':  # six pixels wide: one less in the middle
                    pix = {(x - (x > left + 2), y) for x, y in pix if x != left + 2}
                    right -= 1
                pix = {(x - left + (7 - (right - left + 1)) // 2, y) for x, y in pix}
            return pix, 7
        wide = max(len(r) for r in (CELL_LOW | CELL)[c].split('/')) if c != 'ı' else 6
        return {(x + (1 if wide == 5 else 0), y) for x, y in pix}, 7
    return cell


def box(ch, w, up, down):
    """Lines and blocks that join from cell to cell."""
    h, code, name = up + down, ord(ch), unicodedata.name(ch)
    cx, cy, t = (w - 1) // 2, h // 2, max(1, w // 9)
    flip = lambda s: {(x, up - 1 - y) for x, y in s if 0 <= x < w and 0 <= y < h}
    rect = lambda a, b, c, d: {(x, y) for x in range(a, c) for y in range(b, d)}
    if code >= 0x2580:
        if 0x2581 <= code <= 0x2588:
            return flip(rect(0, h - round(h * (code - 0x2580) / 8), w, h))
        if 0x2589 <= code <= 0x258F:
            return flip(rect(0, 0, max(1, round(w * (0x2590 - code) / 8)), h))
        if 0x2591 <= code <= 0x2593:
            on = {0x2591: lambda x, y: x % 2 == 0 and (y + x // 2 * 2) % 4 == 0 or x % 2 == 0 and y % 4 == (x // 2 * 2 % 4), 0x2592: lambda x, y: (x + y) % 2 == 0, 0x2593: lambda x, y: x % 2 or y % 2}[code]
            return flip({(x, y) for x, y in rect(0, 0, w, h) if on(x, y)})
        mx, my = w // 2, h // 2
        quads = {'UPPER LEFT': rect(0, 0, mx, my), 'UPPER RIGHT': rect(mx, 0, w, my), 'LOWER LEFT': rect(0, my, mx, h), 'LOWER RIGHT': rect(mx, my, w, h)}
        special = {0x2580: rect(0, 0, w, my), 0x2590: rect(mx, 0, w, h), 0x2594: rect(0, 0, w, max(1, h // 8)), 0x2595: rect(w - 1, 0, w, h)}
        if code in special:
            return flip(special[code])
        return flip(set().union(*(q for n, q in quads.items() if n in name)))
    if 'DIAGONAL' in name:
        up_ = {(round((h - 1 - y) * (w - 1) / (h - 1)), y) for y in range(h)}
        dn_ = {(round(y * (w - 1) / (h - 1)), y) for y in range(h)}
        return flip(up_ if code == 0x2571 else dn_ if code == 0x2572 else up_ | dn_)
    words = name.replace('BOX DRAWINGS ', '').replace('ARC ', '').replace('SINGLE', 'LIGHT').split()
    if 'DASH' in words:
        words = [words[0], words[-1]]
    arms, style, pend = {}, None, []
    both = {'HORIZONTAL': ['LEFT', 'RIGHT'], 'VERTICAL': ['UP', 'DOWN']}
    leading = words[0] in ('LIGHT', 'HEAVY', 'DOUBLE')
    for word in words:
        if word in ('LIGHT', 'HEAVY', 'DOUBLE'):
            style = word
            if not leading:
                for d in pend:
                    arms[d] = style
                pend = []
        elif word != 'AND':
            for d in both.get(word, [word]):
                arms[d] = style
                pend.append(d)
    def arm(d, r, end=0):
        """A line of width 2r+t from the middle (or end pixels before it) to an edge."""
        return {'LEFT': rect(0, cy - r, cx + t + end, cy + t + r), 'RIGHT': rect(cx - end, cy - r, w, cy + t + r),
                'UP': rect(cx - r, 0, cx + t + r, cy + t + end), 'DOWN': rect(cx - r, cy - end, cx + t + r, h)}[d]
    dbl = [d for d, s in arms.items() if s == 'DOUBLE']
    pix = set().union(*[arm(d, t, t) for d in dbl]) if dbl else set()
    core = set().union(*[arm(d, 0) for d in dbl]) if dbl else set()
    pix -= core
    for d, s in arms.items():
        if s == 'LIGHT':
            a = arm(d, 0)
            if dbl:  # stop at the double line, or reach across a corner of it
                a -= core if len(dbl) == 2 else set()
            pix |= a
        elif s == 'HEAVY':
            pix |= arm(d, t, t) if t == 1 and w > 8 else arm(d, 0) | {(x + (d in ('UP', 'DOWN')), y + (d in ('LEFT', 'RIGHT'))) for x, y in arm(d, 0)}
    return flip(pix)


def braille(ch, w, up, down):
    bits, h = ord(ch) - 0x2800, up + down
    size = max(1, w // 5)
    out = set()
    for bit, (c, r) in enumerate([(0, 0), (0, 1), (0, 2), (1, 0), (1, 1), (1, 2), (0, 3), (1, 3)]):
        if bits >> bit & 1:
            x0, y0 = round(w * (2 * c + 1) / 4 - size / 2), round(h * (2 * r + 1) / 8 - size / 2)
            out |= {(x, up - 1 - y) for x in range(x0, x0 + size) for y in range(y0, y0 + size)}
    return out


def outline(pix):
    """Traces the edges around the pixels, so that joining pixels have no seams."""
    edges = {}
    def add(a, b):
        edges.setdefault(a, []).append(b)
    for x, y in pix:
        if (x - 1, y) not in pix: add((x, y), (x, y + 1))
        if (x, y + 1) not in pix: add((x, y + 1), (x + 1, y + 1))
        if (x + 1, y) not in pix: add((x + 1, y + 1), (x + 1, y))
        if (x, y - 1) not in pix: add((x + 1, y), (x, y))
    pen = TTGlyphPen(None)
    while edges:
        start = at = min(edges)
        d, loop = None, []
        while True:
            nexts = edges[at]
            # Where two loops touch in a corner, turn right to stay on the same pixel.
            to = nexts[0] if len(nexts) == 1 or d is None else min(nexts, key=lambda n: (n[0] - at[0], n[1] - at[1]) != (d[1], -d[0]))
            nexts.remove(to)
            if not nexts:
                del edges[at]
            step = (to[0] - at[0], to[1] - at[1])
            if step != d:
                loop.append(at)
            d, at = step, to
            if at == start:
                break
        pen.moveTo((loop[0][0] * PIXEL, loop[0][1] * PIXEL))
        for px, py in loop[1:]:
            pen.lineTo((px * PIXEL, py * PIXEL))
        pen.closePath()
    return pen.glyph()


def save(family, em, weight, glyphs, up, down, mono, notice, file=None):
    names = ['.notdef'] + [f'u{ord(c):04X}' for c in glyphs]
    fb = FontBuilder(em * PIXEL, isTTF=True)
    fb.setupGlyphOrder(names)
    fb.setupCharacterMap({ord(c): f'u{ord(c):04X}' for c in glyphs})
    width = glyphs['0'][1]
    blank = ({(x, y) for x in range(width - 1) for y in range(7) if x in (0, width - 2) or y in (0, 6)}, width)
    all_ = [blank] + list(glyphs.values())
    shapes = {n: outline(g[0]) for n, g in zip(names, all_)}
    fb.setupGlyf(shapes)
    fb.setupHorizontalMetrics({n: (g[1] * PIXEL, min((x for x, _ in g[0]), default=0) * PIXEL) for n, g in zip(names, all_)})
    fb.setupHorizontalHeader(ascent=round(up * PIXEL), descent=-round(down * PIXEL))
    fb.setupNameTable({'familyName': family, 'styleName': 'Bold' if weight == 700 else 'Regular', 'copyright': notice, 'psName': family.replace(' ', '') + ('-Bold' if weight == 700 else '')})
    fb.setupOS2(sTypoAscender=round(up * PIXEL), sTypoDescender=-round(down * PIXEL), sTypoLineGap=0, usWinAscent=round(up * PIXEL), usWinDescent=round(down * PIXEL), usWeightClass=weight, fsSelection=0x20 if weight == 700 else 0x40)
    fb.setupPost(isFixedPitch=int(mono))
    gasp = newTable('gasp')
    gasp.gaspRange = {0xFFFF: 0}  # whole pixels: nothing to smooth or to hint
    fb.font['gasp'] = gasp
    fb.font.flavor = 'woff2'
    head = fb.font['head']
    head.created = head.modified = 3_800_000_000  # the same input gives the same file
    head.macStyle = int(weight == 700)
    fb.font.recalcTimestamp = False
    file = file or f"{'mono' if mono else 'sans'}{em}{'b' if weight == 700 else ''}.woff2"
    fb.save(os.path.join(OUT, file))
    return f"@font-face {{ font-family: '{family}'; src: url('./{file}') format('woff2'); font-weight: {weight}; font-display: block; }}"


def main(lib):
    os.makedirs(OUT, exist_ok=True)
    css = ['/* Made by scripts/fonts/make.py */']
    lou = 'Based on "MS Sans Serif" by lou. CC BY-SA 3.0.'
    red = 'Drawn from a font by Red Hat, Inc. and Google. SIL Open Font License 1.1.'

    def sans(em, w, get, notice):
        css.append(save(f'W95 {em}', em, w, {c: g for c in ASCII + LATIN + SIGNS if (g := get(c))}, em * 1862 / 2048, em * 412 / 2048, False, notice))

    def mono(em, w, get, cell, up, down, notice):
        glyphs = {c: g for c in ASCII + LATIN + SIGNS if (g := get(c))}
        glyphs |= {c: (box(c, cell, up, down), cell) for c in BOXES} | {c: (braille(c, cell, up, down), cell) for c in BRAILLE}
        css.append(save(f'W95 Mono {em}', em, w, glyphs, up, down, True, notice))

    reg, big = small(lib)
    cell = small_mono(reg)
    sans(11, 400, reg, lou)
    sans(11, 700, big, lou)
    mono(11, 400, cell, 7, 11, 3, lou)
    mono(11, 700, lambda c: (g := cell(c)) and (bold(g)[0], 7), 7, 11, 3, lou)
    for em in SIZES:
        size = round(em * 0.93)  # Liberation Sans is wider than MS Sans Serif
        for w, style in ((400, 'Regular'), (700, 'Bold')):
            sans(em, w, Face(f'{lib}/LiberationSans-{style}.ttf', size).get, red)
            m = Face(f'{lib}/LiberationMono-{style}.ttf', em)
            mono(em, w, m.get, m.get('0')[1], round(em * .95), round(em * .28), red)
    with open(os.path.join(OUT, 'fonts.css'), 'w') as f:
        f.write('\n'.join(css) + '\n')


if __name__ == '__main__':
    main(sys.argv[1])
