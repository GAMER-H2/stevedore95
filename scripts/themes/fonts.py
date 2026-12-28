"""Makes the small fonts of the Windows XP and Windows 7 themes, for computers without Tahoma or Segoe UI.

    python3 scripts/themes/fonts.py DEJAVU SELAWIK

DEJAVU is the ttf folder of dejavu-fonts-ttf 2.37, SELAWIK the unpacked release 1.01 of github.com/microsoft/Selawik.
Needs fonttools and brotli. The fonts only keep the letters of European languages, and get names of their own, as
their licences ask for (licenses/).
"""
import os, sys
from fontTools import subset
from fontTools.ttLib import TTFont

ROOT = os.path.join(os.path.dirname(__file__), '..', '..')
KEEP = [*range(0x20, 0x7f), *range(0xa0, 0x250), *range(0x2c6, 0x2de), *range(0x370, 0x400), *range(0x400, 0x460), *range(0x1e80, 0x1e86), 0x1e9e, *range(0x2010, 0x2028), *range(0x2030, 0x203b), 0x20ac, 0x2122, *range(0x2190, 0x2196), 0x2212, 0x221e, 0x2248, 0x2260, 0x2264, 0x2265, 0x25cf, 0x2713]

def make(src, out, family, style):
    f = TTFont(src)
    o = subset.Options(flavor='woff2', layout_features=['kern', 'liga', 'mark', 'ccmp', 'locl'], hinting=True, name_IDs=['*'], notdef_outline=True)
    s = subset.Subsetter(o)
    s.populate(unicodes=KEEP)
    s.subset(f)
    for r in list(f['name'].names):
        if r.nameID in (1, 16, 21): f['name'].setName(family, r.nameID, r.platformID, r.platEncID, r.langID)
        elif r.nameID in (3, 4): f['name'].setName(f'{family} {style}', r.nameID, r.platformID, r.platEncID, r.langID)
        elif r.nameID == 6: f['name'].setName(f'{family}-{style}'.replace(' ', ''), 6, r.platformID, r.platEncID, r.langID)
    f.flavor = 'woff2'
    f.save(os.path.join(ROOT, 'themes', out))
    print(out, os.path.getsize(os.path.join(ROOT, 'themes', out)))

dejavu, selawik = sys.argv[1:]
for a in ('windows-xp', 'windows-7'): os.makedirs(os.path.join(ROOT, 'themes', a, 'fonts'), exist_ok=True)
make(dejavu + '/DejaVuSansCondensed.ttf', 'windows-xp/fonts/sans.woff2', 'S95 Luna', 'Regular')
make(dejavu + '/DejaVuSansCondensed-Bold.ttf', 'windows-xp/fonts/sans-bold.woff2', 'S95 Luna', 'Bold')
make(selawik + '/selawk.ttf', 'windows-7/fonts/sans.woff2', 'S95 Aero', 'Regular')
make(selawik + '/selawksb.ttf', 'windows-7/fonts/sans-bold.woff2', 'S95 Aero', 'Bold')
