#!/usr/bin/env python3
"""Makes the fonts for Japanese, Chinese and Korean, and the symbols of the Wingdings language.

    pip install fonttools brotli freetype-py
    python3 scripts/fonts/more.py <directory>

The directory holds, all under the SIL Open Font License 1.1:
    fusion-pixel-{10,12}px-proportional-{ja,zh_hans,ko}.ttf   https://github.com/TakWolf/fusion-pixel-font
    unifont.otf, unifont_jp.otf                               https://unifoundry.com/unifont
    NotoSansSymbols-Regular.ttf, NotoSansSymbols2-Regular.ttf https://github.com/notofonts/symbols

The first two are pixel fonts already. Each is used at whole multiples of its own size, whichever is nearest to the
text around it, and browsers load a file only when a page has such characters.
"""
import os, sys
from concurrent.futures import ProcessPoolExecutor
from fontTools import subset
from fontTools.ttLib import TTFont
from make import ASCII, OUT, SIZES, Face, save

HAN = 'U+3000-30FF,U+3100-312F,U+31F0-31FF,U+3200-33FF,U+4E00-9FFF,U+FF00-FFEF'
HANGUL = 'U+3130-318F,U+AC00-D7A3'


def native(em):
    """The pixel font for a text size, and its size there."""
    return (12, 12) if em < 15 else (16, 16) if em < 19 else (10, 20) if em < 24 else (12, 24)


def cut(source, ranges, to):
    o = subset.Options(flavor='woff2', layout_features=[], name_IDs=[0, 13, 14], notdef_outline=True, hinting=False)
    font = TTFont(source, recalcTimestamp=False)
    s = subset.Subsetter(o)
    s.populate(unicodes=subset.parse_unicodes(ranges.replace('U+', '')))
    s.subset(font)
    name = 'W95 CJK'  # the original names are reserved for the original files
    for i in (1, 4, 6):
        font['name'].setName(name.replace(' ', '') if i == 6 else name, i, 3, 1, 0x409)
    if 'CFF ' in font:
        cff = font['CFF '].cff
        cff.fontNames = ['W95CJK']
        for k in ('FullName', 'FamilyName'):
            setattr(cff.topDictIndex[0], k, name)
    subset.save_font(font, os.path.join(OUT, to), o)


# What each key gives in Wingdings.
KEYS = '!"#$%&\'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~'
SIGNS = ('🖉✂✁👓🕭🕮🕯🕿✆🖂🖃📪📫📬📭🗀🗁🗋🗏🗐🗄⌛🖮🖰🖲🖳🖴🖫🖬✇✍🖎✌👌👍👎☜☞☝☟🖐☺😐☹💣☠🏳🏱✈☼🌢❄🕆✞🕈✠✡☪'
         '☯✾☸♈♉♊♋♌♍♎♏♐♑♒♓🙰🙵●❍■□🞐❑❒⬧⧫◆❖⬥⌧⮹⌘🏵🏶❝❞')
assert len(KEYS) == len(SIGNS) == 94


def wingdings(src, em):
    # A little smaller than letters, as they are twice as wide.
    faces = [Face(f'{src}/{f}', em) for f in ('NotoSansSymbols2-Regular.ttf', 'NotoSansSymbols-Regular.ttf')]
    out = {' ': (set(), max(3, em // 3))}
    for key, sign in zip(KEYS, SIGNS):
        pix = next(g[0] for f in faces if (g := f.get(sign)) and g[0])
        x0, y0 = min(x for x, _ in pix), min(y for _, y in pix)
        w, h = max(x for x, _ in pix) - x0 + 1, max(y for _, y in pix) - y0 + 1
        base = max(-em // 5, round(em * .36 - h / 2))  # in the middle of a capital letter
        out[key] = {(x - x0, y - y0 + base) for x, y in pix}, w + max(1, em // 9)
    return out


def main(src):
    css = ['/* Made by scripts/fonts/more.py */']
    jobs = [(f'{src}/fusion-pixel-{size}px-proportional-{lang}.ttf', ranges, f'cjk{size}{lang[:2]}.woff2')
            for size in (10, 12) for lang, ranges in (('ja', HAN), ('zh_hans', HAN), ('ko', HANGUL))]
    jobs += [(f'{src}/{file}.otf', ranges, f'cjk16{lang}.woff2') for lang, ranges, file in (('ja', HAN, 'unifont_jp'), ('zh', HAN, 'unifont'), ('ko', HANGUL, 'unifont'))]
    with ProcessPoolExecutor(5) as pool:
        list(pool.map(cut, *zip(*jobs)))
    for em in [11, *SIZES]:
        size, px = native(em)
        for lang in ('ja', 'zh'):
            for part, ranges in ((lang, HAN), ('ko', HANGUL)):
                css.append(f"@font-face {{ font-family: 'W95 {lang} {em}'; src: url('./cjk{size}{part}.woff2') format('woff2'); size-adjust: {px / em * 100:.5f}%; unicode-range: {ranges}; font-display: swap; }}")
        save(f'W95 Wingdings {em}', em, 400, wingdings(src, em), em * 1862 / 2048, em * 412 / 2048, False,
             'Drawn from Noto Sans Symbols. Copyright 2022 The Noto Project Authors. SIL Open Font License 1.1.', f'wing{em}.woff2')
        css.append(f"@font-face {{ font-family: 'W95 Wingdings {em}'; src: url('./wing{em}.woff2') format('woff2'); font-display: block; }}")
    with open(os.path.join(OUT, 'more.css'), 'w') as f:
        f.write('\n'.join(css) + '\n')


main(sys.argv[1])
