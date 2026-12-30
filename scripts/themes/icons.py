"""Draws the icons of the Windows XP and Windows 7 themes: python3 scripts/themes/icons.py

Every icon is made of the same shapes in both, but each theme has its own colours, outlines and light, and its own
drawing where the two versions of Windows really differed. All of it was drawn for Stevedore95.
"""
import json, math, os, re, sys

ROOT = os.path.join(os.path.dirname(__file__), '..', '..')
n = lambda v: f'{v:.2f}'.rstrip('0').rstrip('.') if isinstance(v, float) else str(v)


class Pic:
    """An SVG of 48x48."""
    def __init__(self, seven, size=48):
        self.seven, self.size, self.defs, self.out = seven, size, [], []

    def _def(self, text):
        self.defs.append(text.replace('ID', f'g{len(self.defs)}'))
        return f'url(#g{len(self.defs) - 1})'

    def lin(self, *stops, to=(0, 1)):
        k = len(stops) - 1
        s = ''.join(self._stop(c, i / k if k else 0) for i, c in enumerate(stops))
        x = '' if to == (0, 1) else f' x2="{to[0]}" y2="{to[1]}"'
        return self._def(f'<linearGradient id="ID"{x or " x2=\"0\" y2=\"1\""}>{s}</linearGradient>')

    def _stop(self, c, at):
        if isinstance(c, tuple): c, at = c
        o = ''
        if '/' in c:
            c, a = c.split('/')
            o = f' stop-opacity="{a}"'
        return f'<stop offset="{n(at)}" stop-color="{c}"{o}/>'

    def rad(self, *stops, at=(.5, .5, .5), f=None):
        k = len(stops) - 1
        fo = f' fx="{f[0]}" fy="{f[1]}"' if f else ''
        return self._def(f'<radialGradient id="ID" cx="{at[0]}" cy="{at[1]}" r="{at[2]}"{fo}>' + ''.join(self._stop(c, i / k) for i, c in enumerate(stops)) + '</radialGradient>')

    def path(self, d, fill='none', stroke=None, w=1, more=''):
        s = f' stroke="{stroke}"' + (f' stroke-width="{n(w)}"' if w != 1 else '') if stroke else ''
        self.out.append(f'<path fill="{fill}"{s}{" " + more if more else ""} d="{d}"/>')

    def rect(self, x, y, w, h, r=0, fill='none', stroke=None, sw=1, more=''):
        s = f' stroke="{stroke}"' + (f' stroke-width="{n(sw)}"' if sw != 1 else '') if stroke else ''
        self.out.append(f'<rect x="{n(x)}" y="{n(y)}" width="{n(w)}" height="{n(h)}"{f" rx=\"{n(r)}\"" if r else ""} fill="{fill}"{s}{" " + more if more else ""}/>')

    def circ(self, x, y, r, fill='none', stroke=None, w=1, ry=None):
        s = f' stroke="{stroke}"' + (f' stroke-width="{n(w)}"' if w != 1 else '') if stroke else ''
        self.out.append((f'<ellipse cx="{n(x)}" cy="{n(y)}" rx="{n(r)}" ry="{n(ry)}"' if ry else f'<circle cx="{n(x)}" cy="{n(y)}" r="{n(r)}"') + f' fill="{fill}"{s}/>')

    def ground(self, x=24, y=44, r=19, ry=2.6):
        self.circ(x, y, r, self.rad('#000/.38', '#000/0'), ry=ry)

    def group(self, transform, fn):
        self.out.append(f'<g transform="{transform}">')
        fn()
        self.out.append('</g>')

    def shine(self, d, a='.75', b='.12'):
        self.path(d, self.lin(f'#fff/{a}', f'#fff/{b}'))

    def svg(self):
        d = f'<defs>{"".join(self.defs)}</defs>' if self.defs else ''
        return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {self.size} {self.size}">{d}{"".join(self.out)}</svg>\n'


# --- parts that several icons share

def screen(p, x=5, y=5, w=38, h=28, inside=None, stand=True):
    if stand:
        p.ground()
        if p.seven:
            p.path(f'M{x + w / 2 - 4} {y + h}h8l1.5 6h-11z', p.lin('#5d6b7a', '#c9d2dc'), '#46525f')
            p.path(f'M{x + w / 2 - 11} 43q0-4 6-4h10q6 0 6 4z', p.lin('#f4f7fa', '#9aa8b7'), '#56636f')
        else:
            p.path(f'M{x + w / 2 - 6} {y + h}h12l2 5h-16z', p.lin('#e8e6da', '#aaa694'), '#6c6a5c')
            p.path(f'M{x + w / 2 - 12} 43.5q0-5 5-5.5h14q5 .5 5 5.5z', p.lin('#fbfaf3', '#bdb9a6'), '#6c6a5c')
    if p.seven:
        p.rect(x + .5, y + .5, w - 1, h - 1, 2, p.lin('#5b6875', '#1c242c', '#39444f'), '#161c22')
        ix, iy, iw, ih = x + 3, y + 3, w - 6, h - 6
    else:
        p.rect(x + .5, y + .5, w - 1, h - 1, 3.5, p.lin('#fdfcf6', '#d8d5c5', '#b4b09d'), '#6c6a5c')
        ix, iy, iw, ih = x + 4, y + 3.5, w - 8, h - 8
        p.circ(x + w - 5, y + h - 2.6, 1, '#3fc43f')
    (inside or blue)(p, ix, iy, iw, ih)
    if p.seven:
        p.path(f'M{ix} {iy}h{iw}v{ih * .3:.2f}Q{ix + iw * .5} {iy + ih * .42:.2f} {ix} {iy + ih * .72:.2f}z', p.lin('#fff/.55', '#fff/.08'))
    else:
        p.rect(ix, iy, iw, ih, 1.5, 'none', '#2b3b63')
        p.path(f'M{ix + 1} {iy + 1}h{iw - 2}q-{iw * .7:.1f} 2-{iw - 2} {ih * .55:.1f}z', '#fff', more='opacity=".28"')

def blue(p, x, y, w, h):
    p.rect(x, y, w, h, 0 if p.seven else 1.5, p.lin('#0d5fae', '#2f9be0', '#8fdcf7') if p.seven else p.lin('#5a9bf5', '#1d5fd8', '#0c3ca8', to=(1, 1)))

def dark(p, x, y, w, h):
    p.rect(x, y, w, h, 0 if p.seven else 1.5, p.lin('#2a2f36', '#000') if p.seven else '#05070d')

def sheet(p, x=9, y=3, w=30, h=41, fold=9, tint='#fff'):
    p.ground(x + w / 2, y + h, w * .62, 2)
    c = '#7c8b9b' if p.seven else '#6a7fa8'
    p.path(f'M{x + .5} {y + 1.5}q0-1 1-1h{w - fold - 2}l{fold} {fold}v{h - fold - 2}q0 1-1 1h-{w - 3}q-1 0-1-1z', p.lin(tint, '#fdfdfd', '#dfe8f1' if p.seven else '#d9e3f7', to=(1, 1)), c)
    p.path(f'M{x + w - fold - .5} {y + .5}v{fold - 1}q0 1 1 1h{fold - 1}z', p.lin('#fff', '#b9c7d6' if p.seven else '#a9bde3', to=(1, 1)), c, more='stroke-linejoin="round"')

def lines(p, x, y, w, count, gap=4, c=None, last=.6):
    c = c or ('#9fb0c2' if p.seven else '#7f98cc')
    for i in range(count):
        p.rect(x, y + i * gap, w * (last if i == count - 1 else 1), 1.4, 0, c)

def disc(p, x, y, r, top, mid, low, edge, w=1.2):
    """A round button."""
    p.circ(x, y, r, p.rad(top, mid, low, at=(.5, .32, .72)) if p.seven else p.rad('#fff', (top, .18), (mid, .6), low, at=(.36, .3, .8)), edge, w)
    if p.seven:
        p.path(f'M{x - r * .86:.2f} {y - .5}A{r * .88:.2f} {r * .88:.2f} 0 0 1 {x + r * .86:.2f} {y - .5}Q{x} {y - r * .28:.2f} {x - r * .86:.2f} {y - .5}z', p.lin('#fff/.85', '#fff/.15'))
    else:
        p.circ(x, y, r - 1.3, 'none', '#fff', .9)
        p.out[-1] = p.out[-1].replace('/>', ' stroke-opacity=".45"/>')

GREEN = ('#c5f59a', '#4fbf2b', '#1c7a10', '#165c0c')
RED = ('#ffb39a', '#e2381c', '#96140a', '#7a0f06')
BLUE = ('#a5dbff', '#2f7ddb', '#0e3f96', '#0b3078')
GOLD = ('#fff3a8', '#f6b81a', '#c47603', '#8f5600')

def arrow(p, x, y, s, way=0, cols=GREEN):
    """A fat arrow that points up, turned by way degrees."""
    d = 'M0-10L10 1H5V10H-5V1H-10z'
    p.group(f'translate({n(x)} {n(y)}) rotate({way}) scale({n(s)})', lambda: (
        p.path(d, p.lin(cols[0], cols[1], cols[2]), cols[3], 1.6, 'stroke-linejoin="round"'),
        p.path('M0-7.6L6.6-.6H3.6V3Q0 1.4-3.6 3V-.6H-6.6z', '#fff', more='opacity=".35"')))

def tick(p, x, y, s, cols=GREEN):
    p.group(f'translate({n(x)} {n(y)}) scale({n(s)})', lambda: (
        p.path('M-9 0L-5.4-3.6L-2-.2L6-9.4L10-6L-1.8 8z', p.lin(cols[0], cols[1], cols[2]), cols[3], 1.4, 'stroke-linejoin="round"'),))

def drive(p, y=22, led='#5dff3c'):
    if p.seven:
        p.path(f'M8 {y}h32l5 9H3z', p.lin('#fbfcfd', '#c3ccd6'), '#66727e', more='stroke-linejoin="round"')
        p.rect(3, y + 9, 42, 11, 1.5, p.lin('#eef2f6', '#aab5c1', '#8794a2'), '#55616d')
        p.rect(7, y + 13, 20, 2, 1, '#5b6773')
    else:
        p.path(f'M9 {y}h30l6 9H3z', p.lin('#fff', '#dcdbd0'), '#6c6a5c', more='stroke-linejoin="round"')
        p.rect(3, y + 9, 42, 12, 2, p.lin('#f4f3ea', '#c9c6b5', '#a5a18d'), '#6c6a5c')
        p.rect(7, y + 14, 20, 2.4, 1, '#77746a')
    p.circ(39, y + 15, 1.7, led, '#1c5c10', .7)

def folder(p, k=1.0, papers=True):
    if p.seven:
        edge = '#a98a3e'
        p.path('M7 40V9q0-2 2-2h10l3 3.5h16q2 0 2 2V40z', p.lin('#f7e3a0', '#e3bd58'), edge)
        if papers:
            p.path('M11 37V14.5h26V37z', p.lin('#fff', '#e6eef6'), '#b9c3cd', .8)
            p.path('M13 37V17.5h26V37z', p.lin('#fff', '#d9e6f3'), '#b9c3cd', .8)
        p.path('M4.6 42.5L2.6 22q-.2-2 1.9-2h39q2.1 0 1.9 2l-2 20.5q-.2 1.5-1.8 1.5H6.4q-1.6 0-1.8-1.5z', p.lin('#fdf2c4', '#f3d680', '#e4b850'), edge)
        p.path('M4.2 23q-.1-1.5 1.4-1.5h36.8q1.5 0 1.4 1.5l-.7 7.5Q24 27 5 32z', p.lin('#fff/.8', '#fff/.1'))
    else:
        edge = '#a4781c'
        p.ground(24, 42, 21, 2.4)
        p.path('M4 39V11q0-3 3-3h10q2 0 3 1.6l1.4 2.4H40q3 0 3 3v24z', p.lin('#ffe38a', '#f0b93b'), edge)
        p.path('M4 40V17.5q0-2 2-2h37q2 0 2 2V38q0 3-3 3H7q-3 0-3-1z', p.lin('#fff7c4', '#ffe07a', '#f7bd3a', to=(.6, 1)), edge)
        p.path('M5.4 38V17.8q0-1 1-1h36.2q1 0 1 1', 'none', '#fffbe0', 1.2)

def bin_(p, full=False):
    """The Recycle Bin: of white plastic in XP, of glass in 7."""
    p.ground(24, 43, 17, 2.8)
    top, low, edge = (('#f4fbff/.95', '#a9c6de/.85', '#5f7f9b') if p.seven else ('#ffffff', '#b9cbe6', '#6a7fa8'))
    p.circ(24, 13, 15.5, p.lin('#5e7c96', '#a9c3d8') if p.seven else p.lin('#8fa3c4', '#cdd9ec'), edge, 1, ry=4)
    if full:
        line = '#7c8b9b' if p.seven else '#6a7fa8'
        p.path('M13 13L10.500 5.500L19 2.500L23 13z', p.lin('#fff', '#d5e0ec', to=(1, 1)), line, .9, 'stroke-linejoin="round"')
        p.path('M20 14L22.500 3.500L33 5.500L31 14z', p.lin('#fff', '#dfe8f1', to=(1, 1)), line, .9, 'stroke-linejoin="round"')
        p.path('M29 14L32 7.500L37.500 10L35 14z', p.lin('#fffbe0', '#f0dc8a', to=(1, 1)), '#a08a3c', .9, 'stroke-linejoin="round"')
        p.path('M24.500 7.200L30 8.300M24 9.700L29.500 10.800', 'none', '#9fb0c2', 1)
    p.path('M8.500 13.500Q24 21 39.500 13.500L35.500 41Q24 45.500 12.500 41z', p.lin((top, 0), (low, .55), (top, 1), to=(1, 0)) if p.seven else p.lin((low, 0), (top, .35), (low, 1), to=(1, 0)), edge, 1, 'stroke-linejoin="round"')
    p.path('M8.500 13A15.500 4 0 0 0 39.500 13', 'none', '#fff', 1.400)
    a, c, e = ('#9be06a', '#2f9a1c', '#1c6a10') if not p.seven else ('#8fdcff', '#1f7fd0', '#0e4f92')
    for i in range(3):
        p.group(f'translate(24 29.500) rotate({i * 120})', lambda: p.path('M-4.500-6.500L-1.500-9.300H2.500L4.800-6L6.600-7.200L6-1.600L.800-3.600L2.500-4.700L.800-7L-2.300-3.900z', p.lin(a, c), e, .7, 'stroke-linejoin="round"'))
    if p.seven: p.path('M11 17Q17 19.500 22 19.700L20 40.500Q16.500 40.500 14.300 39.700z', p.lin('#fff/.7', '#fff/.05'))

def crate(p):
    """A shipping container."""
    p.ground(24, 42, 22, 2.6)
    a, b, c, e = ('#8fd0ff', '#2f86d6', '#11539c', '#0c3c74') if p.seven else ('#9cc9ff', '#3b82e6', '#1b4fb0', '#10357e')
    p.path('M3 15L11 8H45L37 15z', p.lin('#dff1ff', a), e, more='stroke-linejoin="round"')
    p.path('M37 15L45 8V33L37 41z', p.lin(b, c), e, more='stroke-linejoin="round"')
    p.rect(3, 15, 34, 26, 0, p.lin(a, b, c), e, more='stroke-linejoin="round"')
    for i in range(6):
        x = 7 + i * 5
        p.rect(x, 18, 2.2, 20, 0, '#fff', more='opacity=".38"')
        p.rect(x + 2.2, 18, 1.2, 20, 0, c, more='opacity=".7"')
    p.path('M41 13V36', 'none', e, 1)

def gear(p, x, y, r, cols, teeth=8, hole=.36):
    d = ''
    for i in range(teeth):
        a = 2 * math.pi * i / teeth
        for t, q in ((-.30, .78), (-.19, 1), (.19, 1), (.30, .78)):
            b = a + t * 2 * math.pi / teeth * 1.15
            d += f'{"L" if d else "M"}{x + r * q * math.sin(b):.2f} {y - r * q * math.cos(b):.2f}'
    h = r * hole
    p.path(d + f'zM{x - h:.2f} {y}a{h:.2f} {h:.2f} 0 1 0 {2 * h:.2f} 0a{h:.2f} {h:.2f} 0 1 0-{2 * h:.2f} 0z', p.lin(*cols[:3]), cols[3], 1.1, 'fill-rule="evenodd" stroke-linejoin="round"')
    p.circ(x, y, h + 1.6, 'none', '#fff', .9)
    p.out[-1] = p.out[-1].replace('/>', ' stroke-opacity=".6"/>')

STEEL = ('#fafcfe', '#aebccb', '#6d7f93', '#445365')

def shield(p, x=8, y=4, s=1.0, quarters=True):
    d = 'M16 0Q22 4 32 4Q33 26 16 38Q-1 26 0 4Q10 4 16 0z'
    def draw():
        p.path(d, p.lin(*(('#eef4fa', '#8ea3b8') if p.seven else ('#fdfdf6', '#9db2d8'))), '#33527c' if not p.seven else '#42566b', 1.2)
        inner = 'M16 3.4Q21.5 6.6 29 6.8Q29 23.5 16 33.8Q3 23.5 3 6.8Q10.5 6.6 16 3.4z'
        i = p._def(f'<clipPath id="ID"><path d="{inner}"/></clipPath>')
        p.out.append(f'<g clip-path="{i}">')
        a, b = (('#5fb2ff', '#0f4fb5'), ('#fff08a', '#e9a300')) if quarters else (GREEN[:2], GREEN[:2])
        p.rect(0, 0, 16, 18, 0, p.lin(*a)); p.rect(16, 0, 16, 18, 0, p.lin(*b))
        p.rect(0, 18, 16, 20, 0, p.lin(*b)); p.rect(16, 18, 16, 20, 0, p.lin(*a))
        p.path('M0 0H32V14Q16 12 0 22z', p.lin('#fff/.6', '#fff/.08'))
        p.out.append('</g>')
    p.group(f'translate({x} {y}) scale({n(s)})', draw)

def globe(p, x=24, y=24, r=17):
    disc(p, x, y, r, '#d3f0ff', '#3b97e8', '#0d3f9a', '#0a2f78')
    i = p._def(f'<clipPath id="ID"><circle cx="{x}" cy="{y}" r="{r - 1}"/></clipPath>')
    p.out.append(f'<g clip-path="{i}">')
    land = p.lin('#b9ee7a', '#3f9e23')
    p.group(f'translate({x} {y}) scale({r / 17:.3f})', lambda: (
        p.path('M-15-6Q-10-14-3-15Q2-12-2-9Q-3-5-7-4Q-9 1-13 0z', land, '#2a6f18', .6),
        p.path('M-8 3Q-1 1 0 6Q-3 12-5 16Q-10 12-8 3z', land, '#2a6f18', .6),
        p.path('M4-12Q12-12 16-5L16 4Q12 6 11 2Q6 2 5-3Q8-7 4-12z', land, '#2a6f18', .6),
        p.path('M7 8Q12 6 13 9Q10 14 7 13z', land, '#2a6f18', .6)))
    p.out.append('</g>')
    p.path(f'M{x - r * .8:.2f} {y - r * .1:.2f}A{r * .84:.2f} {r * .84:.2f} 0 0 1 {x + r * .8:.2f} {y - r * .1:.2f}Q{x} {y - r * .5:.2f} {x - r * .8:.2f} {y - r * .1:.2f}z', p.lin('#fff/.7', '#fff/.1'))

def disk3(p, y, led=True):
    a, b, c, e = ('#f6f9fb', '#b8c4cf', '#8392a1', '#4e5c69') if p.seven else ('#fbfaf3', '#cfccbc', '#a19d89', '#6c6a5c')
    p.path(f'M5 {y}v7a19 5.5 0 0 0 38 0v-7z', p.lin(a, b, c, to=(1, 0)), e)
    p.circ(24, y, 19, p.lin('#fff', b), e, ry=5.5)
    if led: p.circ(37, y + 7.4, 1.4, '#5dff3c', '#1c5c10', .6)

def person(p):
    skin = p.lin('#ffe6c9', '#f0b684')
    c = ('#7fd0ff', '#2f86d6', '#0e4c94', '#0c3a72') if p.seven else ('#8fd06a', '#3f9a2b', '#1f6412', '#174b0d')
    p.ground(24, 44, 18, 2)
    p.path('M7 43Q6 30 17 28H31Q42 30 41 43Q24 46 7 43z', p.lin(*c[:3]), c[3])
    p.path('M18 28Q24 35 30 28L27 25H21z', skin, '#a8714a', .8)
    p.path('M9.5 41Q9 32 17.5 30Q14 35 14.5 41z', '#fff', more='opacity=".3"')
    p.circ(24, 16.5, 10, skin, '#a8714a', ry=11.5)
    h = ('#7b5a3a', '#3f2a18') if p.seven else ('#c98a35', '#7d4b12')
    p.path('M13.5 17Q11 4 24 3.5Q37 4 34.5 17Q34 11 29 9.5Q21 12 16 10Q14 12 13.5 17z', p.lin(*h), h[1], .8)

def window(p, x, y, w, h, body=None):
    t = p.lin('#bfe0fa', '#6ba4d8') if p.seven else p.lin('#4a96ff', '#0a4fe0')
    e = '#3a5f86' if p.seven else '#0a2f9a'
    p.rect(x + .5, y + .5, w - 1, h - 1, 2.5, t, e)
    p.rect(x + 2, y + 7, w - 4, h - 9, 0, body or p.lin('#fff', '#e9eef5'), e, .7)
    p.rect(x + w - 7, y + 2.2, 4.6, 3.4, 1, p.lin('#ffb59d', '#d23415'), '#fff', .6)


# --- the icons

def computer(p): screen(p)
def desktop(p):
    def inside(p, x, y, w, h):
        p.rect(x, y, w, h, 0 if p.seven else 1.5, p.lin('#2e7fd0', '#9ad4f5') if p.seven else p.lin('#3f86ee', '#a8d0ff'))
        for i in range(2): p.rect(x + 2.5, y + 2.5 + i * 6.5, 4, 4, .8, p.lin('#fff6c0', '#f2b430'), '#8a6210', .5)
        p.rect(x, y + h - 4, w, 4, 0, p.lin('#6d8297', '#1c2733') if p.seven else p.lin('#3f8cf3', '#1941a5'))
        p.rect(x, y + h - 4, 7, 4, 0, p.lin('#9ed7ff', '#1d5fa8') if p.seven else p.lin('#7fd06a', '#2f8a20'))
    screen(p, inside=inside)
def mines(p):
    p.ground()
    for i in range(8):
        a = i * math.pi / 4
        x, y = math.sin(a), math.cos(a)
        p.path(f'M{24 + 12 * x:.1f} {24 + 12 * y:.1f}L{24 + 20 * x:.1f} {24 + 20 * y:.1f}', 'none', '#22262b', 3.6, 'stroke-linecap="round"')
    p.circ(24, 24, 14.5, p.rad('#d8dee6', ('#6b7682', .35), '#14181d', at=(.36, .3, .75)), '#0c0f12')
    if p.seven: p.path('M12 22A12.6 12.6 0 0 1 36 22Q24 17 12 22z', p.lin('#fff/.6', '#fff/.05'))
    p.circ(24, 24, 3, p.rad('#ffb7a0', '#c01808'), '#5c0a02', .7)
def file(p): sheet(p); lines(p, 14, 17, 20, 6)
def unknown(p):
    sheet(p)
    p.path('M18 22.500q0-6.500 6.300-6.500 6.200 0 6.200 5.600 0 3.200-3.300 5.200-2.700 1.700-2.700 4.200', 'none', '#1b57b8' if not p.seven else '#2a6fb5', 3.4, 'stroke-linecap="round"')
    p.circ(24.4, 36.500, 2.2, '#1b57b8' if not p.seven else '#2a6fb5')
def calendar(p):
    p.ground()
    p.rect(5.5, 7.5, 37, 36, 2.5, p.lin('#fff', '#e4ecf5'), '#5a6c80')
    p.path('M5.5 18V10q0-2.5 2.5-2.5h32q2.5 0 2.5 2.5v8z', p.lin('#ff9d86', '#d7321a', '#a81c0c'), '#7a1408')
    for x in (14, 34): p.rect(x - 1.6, 3.5, 3.2, 8, 1.6, p.lin('#fff', '#8d9bab', to=(1, 0)), '#4c5a68', .8)
    for r in range(4):
        for c in range(5):
            if (r, c) not in ((0, 0), (3, 4)): p.rect(9.5 + c * 6.1, 21 + r * 5.4, 4.4, 3.8, .6, p.lin('#6cb5ff', '#1d5fc4') if (r, c) == (2, 2) else '#c4d1df')
    if p.seven: p.shine('M7 9.5h34v3.6Q24 12 7 15.4z', '.6', '.05')
def notepad(p):
    p.ground()
    c = ('#8fd3ff', '#2d86d2', '#125a9e', '#0f4478') if p.seven else ('#9cc4ff', '#3f7fe2', '#1c4fae', '#143a80')
    p.rect(8.5, 6.5, 32, 38, 2.5, p.lin(*c[:3]), c[3])
    p.rect(10.5, 11.5, 28, 30, 0, p.lin('#fff', '#e8f0f8'), '#8ba0b8', .8)
    lines(p, 14, 18, 21, 6, c='#8fb3de')
    for i in range(6): p.rect(12 + i * 4.7, 3.5, 2, 7, 1, p.lin('#fff', '#77869a', to=(1, 0)), '#4a586a', .5)
    p.group('translate(39 23) rotate(38)', lambda: (p.rect(-2.6, -9, 5.2, 21, 0, p.lin('#ffe48a', '#e59a12', to=(1, 0)), '#8c5a06', .8), p.path('M-2.6 12h5.2L0 18z', '#f7dcb4', '#8c5a06', .8), p.path('M-1 15.8h2L0 18z', '#222'), p.rect(-2.6, -11, 5.2, 3, 1, '#e0705e', '#7a1f12', .7)))
def film(p):
    p.ground()
    p.rect(4.5, 8.5, 39, 33, 2, p.lin('#4c5662', '#12161a'), '#0a0c0e')
    for i in range(6):
        for y in (10.5, 35.5): p.rect(7.4 + i * 6, y, 3.6, 3.6, .8, '#eef3f8')
    p.rect(8, 16.5, 32, 17, .5, p.lin('#bfe6ff', '#3c8fd8', '#1d5f9c'))
    p.path('M20 19.5L30 25L20 30.5z', p.lin('#fff', '#d5e4f2'), '#16456f', .9, 'stroke-linejoin="round"')
    if p.seven: p.shine('M8 16.5h32v5Q24 21 8 26z', '.5', '.05')
def sound(p):
    p.ground(20, 43, 15, 2.2)
    c = STEEL if p.seven else ('#fffdf0', '#d9d4bd', '#98927a', '#605c4a')
    p.path('M5.5 18.5q0-2 2-2h6L26 6v36L13.500 31.500h-6q-2 0-2-2z', p.lin(*c[:3]), c[3], 1.2, 'stroke-linejoin="round"')
    p.path('M14 17.500v13', 'none', c[3], 1)
    for i, r in enumerate((6, 11, 16)): p.path(f'M{29 + i * .6:.1f} {24 - r * .82:.1f}A{r} {r} 0 0 1 {29 + i * .6:.1f} {24 + r * .82:.1f}', 'none', ('#1d6fd0', '#3f97ea', '#8cc6f7')[i], 2.8, 'stroke-linecap="round"')
def search(p):
    p.path('M28 29L41 42', 'none', '#6a4a1c' if not p.seven else '#3b4550', 8, 'stroke-linecap="round"')
    p.path('M28.500 29.500L40.500 41.500', 'none', '#e0a850' if not p.seven else '#aebccb', 5, 'stroke-linecap="round"')
    p.circ(19, 19, 14, p.rad('#fff', '#d8f0ff', '#8fcaf2', at=(.4, .35, .75)), '#5a6c80', 1)
    p.circ(19, 19, 13.6, 'none', '#e9eff5' if p.seven else '#c6d3ea', 2.4)
    p.circ(19, 19, 15, 'none', '#4a5a6c' if p.seven else '#33508c', 1)
    p.shine('M8.500 18A10.600 10.600 0 0 1 29.500 18Q19 13 8.500 18z', '.9', '.15')
def pdf(p):
    sheet(p)
    p.rect(4.5, 20.5, 32, 14, 2, p.lin('#ff9f88', '#d8301a', '#9e190a'), '#7a1408')
    p.path('M9 31.500V23.500h3.600q2.800 0 2.800 2.600t-2.800 2.600H11v2.800zM11 27h1.400q1 0 1-.9t-1-.9H11zM18 31.500V23.500h3.200q4 0 4 4t-4 4zM20 29.800h1.100q2 0 2-2.300t-2-2.300H20zM27.600 31.500V23.500h5.400v1.800h-3.400v1.500h3v1.700h-3v3z', '#fff')
    lines(p, 14, 13, 10, 1); lines(p, 14, 38, 20, 1, last=1)
def scene(p, x, y, w, h):
    p.rect(x, y, w, h, 0, p.lin('#4f9ff0', '#c9e8ff'))
    p.circ(x + w * .76, y + h * .28, h * .13, '#fff7a0', '#f2c224', .6)
    p.path(f'M{x} {y + h}V{y + h * .72}L{x + w * .3} {y + h * .4}L{x + w * .52} {y + h * .68}L{x + w * .68} {y + h * .54}L{x + w} {y + h * .8}V{y + h}z', p.lin('#a6e06a', '#3b8f1e'), '#2a6f18', .6)
def picture(p):
    p.ground()
    p.group('rotate(-6 24 24)', lambda: p.rect(8, 8, 34, 29, 1, '#f3f6f9', '#7c8b9b'))
    p.rect(5.5, 9.5, 37, 32, 1, p.lin('#fff', '#eef2f6'), '#66768a')
    scene(p, 9, 13, 30, 24)
    p.rect(9, 13, 30, 24, 0, 'none', '#8798ab', .7)
    if p.seven: p.shine('M9 13h30v7Q24 21 9 29z', '.45', '.05')
def terminal(p):
    if p.seven:
        p.ground()
        window(p, 3, 6, 42, 36, p.lin('#30363d', '#000'))
        p.path('M9 20l5 4-5 4', 'none', '#fff', 2.2, 'stroke-linecap="round" stroke-linejoin="round"'); p.rect(17, 27.500, 9, 2.200, 0, '#fff')
        p.shine('M5 13h38v6Q24 20 5 28z', '.3', '.03')
    else:
        screen(p, inside=lambda p, x, y, w, h: (dark(p, x, y, w, h), p.path(f'M{x + 4} {y + 5}l5 4-5 4', 'none', '#f0f0f0', 2, 'stroke-linecap="round" stroke-linejoin="round"'), p.rect(x + 12, y + 12.500, 8, 2, 0, '#f0f0f0')))
def settings(p):
    p.ground()
    if p.seven:
        gear(p, 20, 21, 17, STEEL, 10); gear(p, 35, 34, 10.500, ('#cdeaff', '#4c9ce0', '#1a5ba6', '#123f74'), 8)
    else:
        p.rect(4.5, 7.5, 31, 34, 2, p.lin('#fff', '#d7e2f5'), '#4a659c')
        for i, c in enumerate((GREEN, RED, BLUE)):
            p.rect(8, 12.500 + i * 9.500, 6, 6, 1, '#fff', '#6a7fa8', .8); tick(p, 11.500, 15 + i * 9.500, .5, c); p.rect(17, 14.800 + i * 9.500, 14, 1.600, 0, '#7f98cc')
        gear(p, 33, 32, 12.500, STEEL, 8)
def ie(p):
    p.ground()
    globe(p, 24, 24, 17.500)
    ring = p.lin('#fff6b0', '#f4b41c', '#b87400', to=(1, 0))
    p.path('M7.500 33Q-1 41 6 42.500Q16 44 32 30Q46 17 44 9.500Q42.500 5 35.500 9.500Q41.500 7.500 41 11.500Q40 18 28 28Q15 38.500 9.500 38Q6 37.500 7.500 33z', ring, '#8f5600', .9, 'stroke-linejoin="round"')
def disk(p): p.ground(); drive(p, 18)
def pool(p):
    p.ground(24, 45, 20, 2)
    for y in (32, 21, 10): disk3(p, y)
def monitor(p):
    def inside(p, x, y, w, h):
        dark(p, x, y, w, h)
        for i in range(1, 4): p.rect(x, y + h * i / 4, w, .6, 0, '#0f7a2a')
        for i in range(1, 6): p.rect(x + w * i / 6, y, .6, h, 0, '#0f7a2a')
        p.path(f'M{x + 1} {y + h * .75}l{w * .16} -{h * .1}l{w * .13} -{h * .42}l{w * .16} {h * .55}l{w * .15} -{h * .3}l{w * .12} {h * .08}l{w * .2} -{h * .36}'.replace(' -', '-'), 'none', '#5dff3c', 1.8, 'stroke-linejoin="round"')
    screen(p, inside=inside)
def viewer(p):
    p.ground()
    window(p, 3, 5, 34, 28); window(p, 11, 13, 34, 29)
    p.path('M16 31Q28 20 40 31Q28 41 16 31z', '#fff', '#33527c', 1.1)
    p.circ(28, 30.800, 4.600, p.rad('#bfe6ff', '#2f7ddb', '#0b3078'), '#0b3078', .8); p.circ(28, 30.800, 1.800, '#04102a'); p.circ(26.600, 29.300, 1.100, '#fff')
def agent(p):
    p.ground()
    steel, line = (p.lin('#f7fafd', '#c3cedb', '#8696aa') if p.seven else p.lin('#ffffff', '#cfdcf0', '#8fa8d0')), '#33475f' if p.seven else '#2c4a86'
    p.path('M24 11V5', 'none', line, 2.400); p.circ(24, 4.500, 2.900, p.rad('#ffd0c0', '#e8432a', '#9c1a08'), '#7a1206', .8)
    p.rect(4, 19, 6, 11, 2.500, steel, line); p.rect(38, 19, 6, 11, 2.500, steel, line)
    p.rect(19, 32, 10, 6, 0, p.lin('#8b9bb0', '#5b6b80'), line); p.rect(11, 36.500, 26, 7.500, 3, steel, line)
    p.rect(8, 11, 32, 22.500, 5, steel, line, 1.200); p.shine('M13 12.500h22q3.500 0 3.500 3.500v3q-14.500 3-29 0v-3q0-3.500 3.500-3.500z', '.9', '.1')
    for x in (17, 31): p.circ(x, 20.500, 4, p.rad('#d8fbff', '#2fa6ea', '#0b3f8c'), '#0b2f66', .9); p.circ(x - 1.200, 19.200, 1.200, '#fff')
    p.path('M17 28.500h14', 'none', line, 1.800, 'stroke-linecap="round"'); p.circ(31.500, 40.200, 1.300, '#4fd64f', '#1c7a1c', .5)
def messages(p):
    p.ground()
    for x, y, c, line, back in (3, 5, GOLD, '#7a5200', True), (15, 16, None, '#33527c', False):
        fill = p.lin('#fff7c0', '#ffe070', '#eeb52a') if back else p.lin('#ffffff', '#eef5ff', '#bcd2f0')
        if back: p.path(f'M{x + 4} {y}h22q4 0 4 4v12q0 4-4 4H{x + 13}l-7 6.500v-6.500h-2q-4 0-4-4V{y + 4}q0-4 4-4z', fill, line, 1.200)
        else: p.path(f'M{x + 4} {y}h22q4 0 4 4v13q0 4-4 4h-2v7l-7.500-7H{x + 4}q-4 0-4-4V{y + 4}q0-4 4-4z', fill, line, 1.200)
        for i, w in enumerate((18, 18, 11) if not back else (16, 5)): p.path(f'M{x + 6} {y + 6 + i * 4.500}h{w}', 'none', '#5b7fb8' if not back else '#b07d10', 1.700, 'stroke-linecap="round"')
def hourglass(p):
    p.ground()
    wood = p.lin(*((GOLD[:3])))
    p.path('M13 8h22q0 9-8.500 16Q35 31 35 40H13q0-9 8.500-16Q13 17 13 8z', p.lin('#ffffff/.95', '#cfe6f7/.9', '#ffffff/.95'), '#4a6a8c', 1.200)
    p.path('M17 15h14q-2 4-7 7.500Q19 19 17 15zM24 27q6 4 8 11.500H16Q18 31 24 27z', p.lin('#ffe28a', '#e0a020')); p.path('M24 22v7', 'none', '#e0a020', 1.200)
    p.rect(10, 4, 28, 5, 2, wood, '#7a5200'); p.rect(10, 39, 28, 5, 2, wood, '#7a5200')
def programs(p):
    p.ground()
    window(p, 4, 6, 40, 36)
    for i, c in enumerate((BLUE, GREEN, GOLD, RED)):
        p.rect(9 + (i % 2) * 16, 16.500 + (i // 2) * 12, 13.500, 9.500, 1.200, p.lin(c[0], c[1], c[2]), c[3], .8)
def shutdown(p):
    p.ground()
    if p.seven: disc(p, 24, 23, 18, *RED)
    else:
        p.rect(5.5, 5.5, 37, 37, 7, p.rad('#ffc9b0', '#e8532c', '#a51c08', at=(.32, .28, .9)), '#fff', 1.8); p.rect(4.500, 4.500, 39, 39, 8, 'none', '#8a1a08', .9)
    p.path('M17.200 16.800A9.800 9.800 0 1 0 30.800 16.800', 'none', '#fff', 3.600, 'stroke-linecap="round"'); p.path('M24 11.500V22', 'none', '#fff', 3.600, 'stroke-linecap="round"')
def logoff(p):
    p.ground()
    if p.seven:
        p.path('M20 4.500h20v39H20z', p.lin('#d9b084', '#8c5a2b'), '#5a3512'); p.path('M20 4.500L34 9v39L20 43.500z', p.lin('#f3cf9f', '#b67a3e'), '#5a3512', more='stroke-linejoin="round"'); p.circ(30.500, 27, 1.700, '#ffe066', '#7a5200', .7)
        arrow(p, 12, 25, 1.050, -90, BLUE)
    else:
        p.rect(5.5, 5.5, 37, 37, 7, p.rad('#fff2b8', '#f0b02a', '#c07208', at=(.32, .28, .9)), '#fff', 1.8); p.rect(4.500, 4.500, 39, 39, 8, 'none', '#8a5206', .9)
        p.path('M22 17A7 7 0 1 0 22 26H36V31M30.500 26V30', 'none', '#fff', 3.200, 'stroke-linejoin="round" stroke-linecap="round"')
def bubble(p, cols, fn):
    if p.seven: p.ground(); disc(p, 24, 23, 18.500, *cols)
    else:
        p.ground(24, 42, 18)
        p.path('M24 4C36 4 44 11 44 20.500S36 37 26 37L18 43.500 19 36.400C10 34.500 4 28.500 4 20.500 4 11 12 4 24 4z', p.rad('#fff', '#fdfdff', '#c3d2ee', at=(.4, .3, .8)), '#5d7bb5')
    fn('#fff' if p.seven else p.lin('#5a9bf5', '#0c3ca8'))
def info(p): bubble(p, BLUE, lambda c: (p.circ(24, 14 if p.seven else 12, 3, c), p.path('M19.500 18.500H26.500V30H29V33H19V30H21.500V21.500H19.500z' if p.seven else 'M19.500 16.500H26.500V28H29V31H19V28H21.500V19.500H19.500z', c)))
def question(p): bubble(p, BLUE, lambda c: p.group('translate(0 1.500)' if p.seven else 'translate(0 -.800)', lambda: (p.path('M16.500 17Q16.500 9.500 24.200 9.500T32 16.300Q32 19.800 28.600 21.900 26.600 23.200 26.600 25.200H21.400Q21.400 21.400 24.600 19.200 26.600 17.900 26.600 16.300 26.600 14 24.200 14T21.700 17z', c), p.circ(24, 30, 2.900, c))))
def warning(p):
    p.ground()
    p.path('M21.200 6Q24 1.500 26.800 6L44.300 38Q46.500 43 41.500 43H6.500Q1.500 43 3.700 38z', p.lin('#fff6b0', '#ffd21e', '#e59500'), '#8f5600', 1.300, 'stroke-linejoin="round"')
    p.path('M22.600 8Q24 6 25.400 8L42 38.500Q43 40.800 41 40.800H7Q5 40.800 6 38.500z', 'none', '#fffce0', 1.100)
    p.path('M21.300 15.500H26.700L25.700 29.500H22.300z', '#1b1b1b'); p.circ(24, 34.800, 2.700, '#1b1b1b')
    if p.seven: p.shine('M22.600 8Q24 6 25.400 8L34 23.800Q24 21 11.500 28.400z', '.7', '.05')
def error(p): p.ground(); disc(p, 24, 23, 18.500, *RED); p.path('M17 16L31 30M31 16L17 30', 'none', '#fff', 5, 'stroke-linecap="round"')
def tasks(p):
    p.ground(); window(p, 4, 5, 40, 37)
    for i, w in enumerate((26, 17, 22, 10)): p.rect(8, 15 + i * 6.300, 31, 4.200, 1, '#e1e8f0'); p.rect(8, 15 + i * 6.300, w, 4.200, 1, p.lin(*(GREEN[:3] if i != 1 else GOLD[:3])))
def user(p): person(p)
def archive(p):
    folder(p)
    p.rect(27.500, 16, 7, 27, 0, p.lin('#b9c3cd', '#7c8b9b') if p.seven else '#8f8a78')
    for i in range(6): p.rect(28 + 3 * (i % 2), 17 + i * 2.600, 3, 1.600, 0, '#fff')
    p.rect(26, 31, 10, 9, 2, p.lin('#fff', '#9fb0c2'), '#55616d', 1.200); p.rect(29.500, 34, 3, 4.500, 1, '#33405a')
def share(p):
    folder(p)
    p.circ(24, 34, 7.500, p.rad('#d8f3ff', '#3fa0e6', '#0e4c94'), '#0c3a72'); p.path('M2 38.500h13M33 38.500h13', 'none', '#33527c', 3.400); p.path('M2 38h13M33 38h13', 'none', '#a5c8ea', 1.800)
    p.path('M20.500 34l3 3 5-6', 'none', '#fff', 2.200, 'stroke-linecap="round" stroke-linejoin="round"')
def backup(p): p.ground(); drive(p, 23); arrow(p, 24, 14, 1.200, 180, GREEN)
def shield_(p): p.ground(); shield(p)
def update(p): p.ground(); globe(p, 21, 22, 17); shield(p, 24, 19, .68)
def updated(p): p.ground(); globe(p, 21, 22, 17); shield(p, 24, 19, .68, False); tick(p, 34.500, 31.500, .9, ('#fff', '#fff', '#e8ffe0', '#165c0c'))
def cd(p, x, y, r):
    p.circ(x, y, r, p.lin('#fff', '#c5d3e2', '#f6d9f0', '#bfeadb', '#dfe8f2', to=(1, 1)), '#66768a'); p.circ(x, y, r * .32, '#eef3f8', '#8798ab', .8); p.circ(x, y, r * .13, '#7c8b9b')
def installer(p):
    p.ground()
    cd(p, 32, 18, 13.500)
    c = ('#a9dcff', '#4c9ce0', '#1a5ba6', '#123f74') if p.seven else ('#ffe9a8', '#eeb23c', '#b87a10', '#7d5206')
    p.path('M3 19L20 14L29 18V41L12 46L3 41z', p.lin(*c[:3]), c[3], more='stroke-linejoin="round"')
    p.path('M3 19L12 23.500V46L3 41z', c[1], c[3], more='stroke-linejoin="round"'); p.path('M3 19L20 14L29 18L12 23.500z', p.lin('#fff', c[0]), c[3], more='stroke-linejoin="round"')
    arrow(p, 20.500, 32, .600, 180, GREEN)
def up(p): folder(p); arrow(p, 32, 30, 1.150)
def turn(p, way):
    p.ground(24, 45, 15, 2)
    disc(p, 24, 23.500, 19.500, *(BLUE if p.seven else GREEN), 1.400)
    p.group(f'translate(24 23.500) rotate({way})', lambda: p.path('M0-11.500L11.500 0L7.500 4L3-.500V11H-3V-.500L-7.500 4L-11.500 0z', '#fff', '#0b3078' if p.seven else '#165c0c', .900, 'stroke-linejoin="round" stroke-opacity=".5"'))
def back(p): turn(p, -90)
def forward(p): turn(p, 90)
def wizard(p):
    p.ground(18, 44, 13, 2)
    window(p, 3, 14, 31, 28)
    p.path('M14 40L35 19', 'none', '#111', 5.400, 'stroke-linecap="round"'); p.path('M14 40L35 19', 'none', '#6a7684', 2, 'stroke-linecap="round"'); p.path('M32.500 21.500L35 19', 'none', '#fff', 4.600, 'stroke-linecap="round"')
    star = lambda x, y, s: p.group(f'translate({x} {y}) scale({s})', lambda: p.path('M0-10L2.400-2.400L10 0L2.400 2.400L0 10L-2.400 2.400L-10 0L-2.400-2.400z', p.rad('#fff', '#ffe45a', '#f0a800'), '#a86c00', .8))
    star(37.500, 13.500, 1.050); star(24, 8, .600); star(43, 29, .500)
def network(p):
    p.ground(24, 45, 20, 2)
    p.path('M14 30v8h20', 'none', '#33527c', 4); p.path('M14 30v8h20', 'none', '#8fc4f2', 2)
    p.group('translate(1 1) scale(.62)', lambda: screen(p, 3, 5, 42, 32, stand=False)); p.group('translate(18 15) scale(.62)', lambda: screen(p, 3, 5, 42, 32, stand=False))
    for x, y in ((14, 25.500), (31, 39.500)): p.path(f'M{x - 6} {y + 2.500}q0-2.500 3-2.500h6q3 0 3 2.500z', p.lin('#fafcfe', '#9aa8b7'), '#56636f', .8)
def link(p):
    p.rect(.8, 29.8, 17.4, 17.4, 2.500 if p.seven else 1, p.lin('#fff', '#e3ebf4'), '#66768a' if p.seven else '#1b2a4a', 1.200)
    c = ('#6cb5ff', '#1d5fc4', '#0b3a86') if p.seven else ('#2b2b2b', '#000', '#000')
    p.path('M8.200 32.500H15.500V39.800L13 37.300Q8.500 39.500 7.300 44.500 2.500 40 5.800 36.500 7.500 35 10.700 35z', p.lin(*c))

def logo(p):
    """The server with its four containers, by the author of Stevedore95, in the light of each theme."""
    p.ground(24, 45, 21, 2)
    cols = [('#ff9a86', '#dc2418', '#96100a', '#6a0a05'), ('#c8ff8e', '#58c41c', '#2a7d06', '#1d5803'), ('#9dbcff', '#2540e0', '#0f1f94', '#0a1566'), ('#fff7a0', '#e8c81a', '#a88404', '#7a5f02')]
    for i, c in enumerate(cols):
        x = 3 + i * 10.6 + (.4 if i > 1 else 0)
        p.rect(x + .5, 4.500, 9.600, 19, 1.600, p.lin(*c[:3]) if p.seven else p.lin(c[0], c[1], c[2], to=(1, 1)), c[3])
        if p.seven: p.path(f'M{x + 1.4:.2f} 5.400h7.800v7.600q-4-.6-7.800 2z', p.lin('#fff/.8', '#fff/.12'))
        else: p.rect(x + 2, 6, 2, 8, 1, '#fff', more='opacity=".85"')
    if p.seven:
        p.rect(2.500, 21.500, 43, 22, 2.500, p.lin('#6b7886', '#2a323b', '#0e1216', '#39434e'), '#07090b')
        p.path('M3.500 24q0-1.500 1.500-1.500h38q1.500 0 1.500 1.500v6.500Q24 30.500 3.500 34.500z', p.lin('#fff/.5', '#fff/.06'))
        dark_, light = '#000', '#8fd0ff'
    else:
        p.rect(2.500, 21.500, 43, 22, 3.500, p.lin('#fdfcf6', '#d6d2c0', '#a29d87'), '#5c5a4c')
        p.rect(3.700, 22.700, 40.600, 19.600, 2.500, 'none', '#fff', 1, 'opacity=".7"')
        dark_, light = '#3a3930', '#3a3930'
    for i in range(3): p.rect(7.500 + i * 5, 26, 2.600, 12, 1.300, dark_, None if not p.seven else '#5b6773', .6)
    if p.seven:
        p.circ(35, 32.500, 7, p.rad('#bfe6ff', '#1d6fc0', '#06223f'), '#8fa3b6', .9)
    else: p.circ(35, 32.500, 7, p.rad('#8d8a7a', '#4a483d'), '#2b2a22', .9)
    for a in range(4): p.group(f'translate(35 32.500) rotate({a * 90 + 12})', lambda: p.path('M0-1Q-4-3-2-6.200Q3-6 0-1z', '#eaf6ff' if p.seven else '#e6e3d4'))
    p.circ(35, 32.500, 1.500, '#fff', dark_, .6)
    p.circ(7.500, 41, 1.200, '#ff4a30', '#6a0a05', .5)

def fresh(base):
    """Marks an icon as having an update."""
    def draw(p): base(p); arrow(p, 35, 34, 1.200)
    return draw

ALL = dict(computer=computer, bin=bin_, binFull=lambda p: bin_(p, True), folder=folder, archive=archive, desktop=desktop, mines=mines, file=file, unknown=unknown, calendar=calendar, notepad=notepad, film=film, sound=sound, search=search, pdf=pdf, picture=picture, terminal=terminal,
           settings=settings, ie=ie, disk=disk, pool=pool, crate=crate, monitor=monitor, viewer=viewer, agent=agent, messages=messages, hourglass=hourglass, programs=programs, shutdown=shutdown, logoff=logoff, info=info, question=question, warning=warning,
           error=error, tasks=tasks, user=user, share=share, backup=backup, shield=shield_, update=update, updated=updated, newSelf=fresh(logo), logo=logo, installer=installer, up=up, back=back, forward=forward, wizard=wizard,
           network=network, link=link, newApps=fresh(crate), newSystem=fresh(settings), newSecurity=fresh(shield_))


def title(seven):
    """The lettering, which is in web/src/ui/logo.ts."""
    src = open(os.path.join(ROOT, 'web/src/ui/logo.ts')).read()
    word, year = (re.search(rf"{k} = '([^']+)'", src)[1] for k in ('stevedore', 'ninetyFive'))
    p = Pic(seven)
    if seven:
        glow = '<filter id="f" x="-10%" y="-50%" width="120%" height="200%"><feGaussianBlur stdDeviation="2.4"/></filter>'
        body = f'<g filter="url(#f)" fill="#7fd0ff" opacity=".7"><path d="{word}"/><path d="{year}"/></g><path fill="{p.lin("#fff", "#dff1ff")}" d="{word}"/><path fill="{p.lin("#fff", "#9fdcff")}" d="{year}"/>'
    else:
        glow = ''
        body = f'<g fill="#000" opacity=".35" transform="translate(1.200 1.400)"><path d="{word}"/><path d="{year}"/></g><path fill="#fff" d="{word}"/><path fill="{p.lin("#ffc34d", "#f47a0c")}" d="{year}"/>'
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="-4 -4 460 67"><defs>{glow}{"".join(p.defs)}</defs>{body}</svg>\n'


if __name__ == '__main__':
    want = set(re.findall(r'^  (\w+)[:,]', re.search(r'const art = \{(.*?)\n\}', open(os.path.join(ROOT, 'web/src/ui/icons.ts')).read(), re.S)[1], re.M)) | {'newApps', 'newSystem', 'newSecurity'}
    if want != set(ALL): sys.exit(f'not the same icons as the desktop has: {want ^ set(ALL)}')
    for seven, name in ((False, 'windows-xp'), (True, 'windows-7')):
        to = os.path.join(ROOT, 'themes', name)
        os.makedirs(os.path.join(to, 'icons'), exist_ok=True)
        for k, fn in ALL.items():
            p = Pic(seven)
            fn(p)
            open(os.path.join(to, 'icons', k + '.svg'), 'w').write(p.svg())
        open(os.path.join(to, 'title.svg'), 'w').write(title(seven))
