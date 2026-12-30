// Hand-drawn 16x16 versions of the icons: shrinking the large ones loses their lines. One letter is one pixel.
import { logo16 } from './logo'

const colours: Record<string, string> = {
  K: '#000', W: '#fff', G: '#c0c0c0', D: '#808080', N: '#000080', B: '#0000ff', T: '#008080', C: '#00ffff', Y: '#ffff00', O: '#808000', R: '#ff0000', M: '#800000', E: '#00ff00', F: '#008000',
  P: '#ffe680', S: '#4a90d9', L: '#9cc9f5', A: '#1f5a99', H: '#ffcc99', U: '#804000', V: '#c08040', J: '#c0ffff', X: '#ff5a3c', Q: '#ffd21f', Z: '#2fa84f', I: '#1c64d8',
}
const rows = (s: string) => s.trim().split(/\s+/)
/** Puts a drawing on top of another. */
const over = (base: string[], top: string[], x = 0, y = 0) =>
  base.map((r, j) => [...r].map((c, i) => { const t = top[j - y]?.[i - x]; return t && t !== '.' ? t : c }).join(''))

const screen = (inside: string) => over(rows(`
  KKKKKKKKKKKKKKKK KWWWWWWWWWWWWWGK KWDDDDDDDDDDDDGK KWDDDDDDDDDDDDGK KWDDDDDDDDDDDDGK KWDDDDDDDDDDDDGK KWDDDDDDDDDDDDGK KWDDDDDDDDDDDDGK
  KWDDDDDDDDDDDDGK KWDDDDDDDDDDDDGK KGGGGGGGGGGGGGGK KKKKKKKKKKKKKKKK .....KGGGGK..... ...KKKKKKKKKK... ...KWGGGGGGDK... ...KKKKKKKKKK...`), rows(inside), 2, 2)
const page = rows(`
  ..KKKKKKKKK..... ..KWWWWWWWKK.... ..KWWWWWWWKGK... ..KWWWWWWWKKKK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK..
  ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KWWWWWWWWWWK.. ..KKKKKKKKKKKK..`)
const folder = rows(`
  ................ ................ .KKKKK.......... KWPPPPKKKKKKKK.. KWWWWWWWWWWWWPK. KWPPPPPPPPPPPOK. KWPPPPPPPPPPPOK. KWPPPPPPPPPPPOK.
  KWPPPPPPPPPPPOK. KWPPPPPPPPPPPOK. KWPPPPPPPPPPPOK. KWPPPPPPPPPPPOK. KPOOOOOOOOOOOOK. .KKKKKKKKKKKKK.. ................ ................`)
const drive = rows(`
  ................ ................ ................ ................ ................ .KKKKKKKKKKKKKK. KWWWWWWWWWWWWWDK KWGGGGGGGGGGGGDK
  KWGKKKKKKKGGEEDK KWGDDDDDDDGGGGDK KWGGGGGGGGGGGGDK KDDDDDDDDDDDDDDK .KKKKKKKKKKKKKK. ................ ................ ................`)
const disc = (c: string) => rows(`
  .....KKKKKK..... ...KKccccccKK... ..KccccccccccK.. .KccccccccccccK. .KccccccccccccK. KccccccccccccccK KccccccccccccccK KccccccccccccccK
  KccccccccccccccK KccccccccccccccK KccccccccccccccK .KccccccccccccK. .KccccccccccccK. ..KccccccccccK.. ...KKccccccKK... .....KKKKKK.....`.replaceAll('c', c))
const crate = rows(`
  ................ ................ ................ KKKKKKKKKKKKKKKK KLLLLLLLLLLLLLLK KLSASSASSASSASAK KLSASSASSASSASAK KLSASSASSASSASAK
  KLSASSASSASSASAK KLSASSASSASSASAK KLSASSASSASSASAK KLSSSSSSSSSSSSAK KAAAAAAAAAAAAAAK KKKKKKKKKKKKKKKK ................ ................`)
const gear = rows(`
  ......KKKK...... ..KK.KWGGK.KK... .KWGKKWGGKKGGK.. .KGGGGGGGGGGDK.. ..KGGGGGGGGDK... .KKGGDKKKDGGKKK. KWWGGKTTTKGGGGGK KGGGGKTTTKGGGGDK
  KGGGGKTTTKGGGGDK .KKGGDKKKDGGKKK. ..KGGGGGGGGDK... .KGGGGGGGGGGDK.. .KGGDKKGGKKGDK.. ..KKK.KGDK.KK... ......KGDK...... ......KKKK......`)
const shield = rows(`
  .......KK....... .KKKKKKSWKKKKKK. .KSSSSSSWWWWWWK. .KSSSSSSWWWWWWK. .KSSSSSSWWWWEWK. .KSSSSSSWWWEEWK. .KSSESSSWWEEWWK. .KSSEESSWEEWWWK.
  .KSSSEESEEWWWWK. ..KSSSEEEEWWWK.. ..KSSSSEEWWWWK.. ...KSSSSWWWWK... ....KSSSWWWK.... .....KSSWWK..... ......KSWK...... .......KK.......`)
const basket = rows(`
    ................ ................ ................ .KKKKKKKKKKKKKK. .KWWWWWWWWWWGDK. .KKKKKKKKKKKKKK. ..KWGGGFFGGGDK.. ..KWGGFFFFGGDK..
    ..KWGFGGGGFGDK.. ...KWFFGGFFDK... ...KWFGGGGFDK... ...KWGFFFFGDK... ...KWGGGGGGDK... ...KWGGGGGGDK... ...KDDDDDDDDK... ...KKKKKKKKKK...`)
const back = rows(`
  ................ ................ ......KK........ .....KCK........ ....KCTK........ ...KCTTKKKKKKK.. ..KCTTTCCCCCCK.. .KCTTTTTTTTTTK..
  .KTTTTTTTTTTTK.. ..KTTTTTTTTTTK.. ...KTTTKKKKKKK.. ....KTTK........ .....KTK........ ......KK........ ................ ................`)
/** Marks an icon as having an update. */
const mark = rows('....K.... ...KEK... ..KEEEK.. .KEEEEEK. KEEEEEEEK KKKEEEKKK ..KEEEK.. ..KEEEK.. ..KKKKK..')
const newer = (base: string[]) => over(base, mark, 7, 7)
const monitor = (glyph: string, bg: string) => screen(glyph.replaceAll('.', bg))

const art: Record<string, string[]> = {
  wizard: rows(`
    ............K... ...........KYK.. ..........KYYYK. KKKKKKKKKKKKYK.. KWWWWWWWWWGKKK.. KWNNNNNNNKKKK... KWNNNNNNKMKGK... KWGGGGGKMKGGK...
    KWGGGGKMKGGGK... KWGGGKMKGGGGK... KWGGKMKGGGGGK... KWGKMKGGGGGGK... KWGKKGGGGGGGK... KWGGGGGGGGGGK... KDDDDDDDDDDDK... KKKKKKKKKKKKK...`),
  installer: rows(`
    ..........KKK... ..........KYK... ..........KYK... ........KKKYKKK. .KKKKKKK.KYYYK.. .KWWWWWWWKYK.K.. .KWGGGGGGGKGDK.. .KWNNNNNNGGGDK..
    .KWNNNNNNNNGDK.. .KWGGGGGGGGGDK.. .KWGDDDDDDGGDK.. .KWGGGGGGGGGDK.. .KWGDDDDGGGGDK.. .KWGGGGGGGGGDK.. .KDDDDDDDDDDDK.. .KKKKKKKKKKKKK..`),
  desktop: rows(`
    ................ .KKKKKKKKKKKKKK. .KTTTTTTTTTTTTK. .KTWWTTTTTTTTTK. .KTWWTTTTTTTTTK. .KTTTTTTTTTTTTK. .KTTTTTTTTTTTTK. .KTYYTTTTTTTTTK.
    .KTYYTTTTTTTTTK. .KTTTTTTTTTTTTK. .KTTTTTTTTTTTTK. .KWWWWWWWWWWWWK. .KGGGGGGGGGGGGK. .KKKKKKKKKKKKKK. ................ ................`),
  computer: rows(`
    ..KKKKKKKKKKKK.. ..KWWWWWWWWWGK.. ..KWKKKKKKKKGK.. ..KWKTTTTTTWGK.. ..KWKTTTTTTWGK.. ..KWKTTTTTTWGK.. ..KWKTTTTTTWGK.. ..KWKTTTTTTWGK..
    ..KWWWWWWWWWGK.. ..KGGGGGGGGGGK.. .KKKKKKKKKKKKKK. KWWWWWWWWWWWWWDK KGEGGGGGKKKKKGDK KGGGGGGGGGGGGGDK KDDDDDDDDDDDDDDK KKKKKKKKKKKKKKKK`),
  bin: basket, binFull: over(basket, rows('...KKKKK.KKK.. ..KWWWWWKWWWK. .KWDDDDWKWDDWK'), 1, 0),
  folder, archive: over(folder, rows('KWDK KDWK KWDK KDWK KGGK KGKK KKKK'), 9, 3), crate, shield, settings: gear, disk: drive,
  back,
  forward: back.map((r) => [...r].reverse().join('')),
  up: over(folder, rows('...F... ..FFF.. .FFFFF. FFFFFFF ..FFF.. ..FFF..'), 4, 5),
  share: over(folder, rows('......KKKK...... ......KCTK...... KKKKKKKTTKKKKKK. TTTTTTTTTTTTTTT. KKKKKKKKKKKKKKK.'), 0, 11),
  mines: rows(`
    .......KK....... .......KK....... ..K.KKKKKKKK.K.. ...KKKKKKKKKK... ..KKKKKKKKKKKK.. ..KKKWWKKKKKKK.. ..KKWWWKKKKKKK.. KKKKWWKKKKKKKKKK
    KKKKKKKKKKKKKKKK ..KKKKKKKKKKKK.. ..KKKKKKKKKKKK.. ..KKKKKKKKKKKK.. ...KKKKKKKKKK... ..K.KKKKKKKK.K.. .......KK....... .......KK.......`),
  file: over(page, rows('DDDDDDDD ........ DDDDDDDD ........ DDDDDDDD ........ DDDDD...'), 4, 6),
  unknown: over(page, rows('.NNNN. NN..NN ....NN ...NN. ..NN.. ...... ..NN..'), 5, 6),
  calendar: rows(`
    ....K.....K..... .KKKKKKKKKKKKKK. .KRRKRRRRRKRRRK. .KRRRRRRRRRRRRK. .KKKKKKKKKKKKKK. .KWWWWWWWWWWWWK. .KWDDWDDWDDWDWK. .KWDDWDDWDDWDWK.
    .KWWWWWWNNNNWWK. .KWDDWDNNNNDDWK. .KWDDWDNNNNDDWK. .KWWWWWNNNNWWWK. .KWDDWDDWDDWWWK. .KWDDWDDWDDWWWK. .KWWWWWWWWWWWWK. .KKKKKKKKKKKKKK.`),
  notepad: rows(`
    ...K.K.K.K.K.K.. ..KKCKCKCKCKCKK. ..KCCCCCCCCCCCK. ..KWWWWWWWWWWWK. ..KWWWWWWWWWWWK. ..KWNNNNNNNNNWK. ..KWWWWWWWWWWWK. ..KWNNNNNNNNNWK.
    ..KWWWWWWWWWWWK. ..KWNNNNNNNNNWK. ..KWWWWWWWWWWWK. ..KWNNNNNNWWWWK. ..KWWWWWWWWWWWK. ..KWWWWWWWWWWWK. ..KWWWWWWWWWWWK. ..KKKKKKKKKKKKK.`),
  film: rows(`
    ................ ................ KKKKKKKKKKKKKKKK KWKGGGGGGGGGGKWK KKKGGGGGGGGGGKKK KWKGGGNGGGGGGKWK KKKGGGNNNGGGGKKK KWKGGGNNNNNGGKWK
    KKKGGGNNNNNGGKKK KWKGGGNNNGGGGKWK KKKGGGNGGGGGGKKK KWKGGGGGGGGGGKWK KKKKKKKKKKKKKKKK ................ ................ ................`),
  sound: rows(`
    ................ .......KK....... ......KWK....N.. .....KWPK..N..N. .KKKKWPPK...N.N. KWWWWPPPK.N.N..N KPPPPPPPK..N.N.N KPPPPPPPK..N.N.N
    KPPPPPPPK..N.N.N KPPPPPPPK.N.N..N KOOOOPPPK...N.N. .KKKKOPPK..N..N. .....KOPK....N.. ......KOK....... .......KK....... ................`),
  search: rows(`
    ....KKKKK....... ..KKJJJJJKK..... .KJJWWJJJJJK.... .KJWWJJJJJJK.... KJWWJJJJJJJJK... KJWJJJJJJJJJK... KJJJJJJJJJJJK... KJJJJJJJJJJJK...
    KJJJJJJJJJJJK... .KJJJJJJJJJK.... .KJJJJJJJJJKK... ..KKJJJJJKKKVK.. ....KKKKK..KVVK. ............KVVK .............KVK ..............K.`),
  pdf: over(page, rows('RRRRRRRRRRRRRRR RWWRRWWRRWWWRRR RWRWRWRWRWRRRRR RWWRRWRWRWWRRRR RWRRRWRWRWRRRRR RWRRRWWRRWRRRRR MMMMMMMMMMMMMMM'), 0, 6),
  picture: over(page, rows('KKKKKKKKKK KCCCCCCYYK KCCCCCCYYK KCCFCCCCCK KCFFFCCFCK KFFFFFFFFK KFFFFFFFFK KKKKKKKKKK'), 3, 5),
  terminal: monitor('............ .W.......... ..W......... ...W........ ..W......... .W..WWWW.... ............ ............', 'K'),
  monitor: monitor('............ ....E....... ....E...E... ...E.E..E... EE.E.E.E.E.E ..E..E.E..E. ......E..... ............', 'K'),
  viewer: monitor('............ .KKKKKKKKKK. .KNNNNNNNNK. .KWRWWWWRWK. .KWWRWWRWWK. .KWWWRRWWWK. .KWRRWWRRWK. .KKKKKKKKKK.', 'T'),
  tasks: monitor('............ .....EE..... .....EE..... .EE..EE..... .EE..EE..EE. .EE..EE..EE. .EE..EE..EE. ............', 'K'),
  shutdown: monitor('.....YY..... ..YY.YY.YY.. .YY..YY..YY. .Y...YY...Y. .Y........Y. .YY......YY. ..YYYYYYYY.. ....YYYY....', 'T'),
  update: monitor('.....YY..... ....YYYY.... ...YYYYYY... ..YYYYYYYY.. ....YYYY.... ....YYYY.... ....YYYY.... ............', 'T'),
  updated: monitor('............ .........EE. ........EE.. .EE....EE... ..EE..EE.... ...EEEE..... ....EE...... ............', 'T'),
  ie: over(disc('I'), rows(`
    ................ ............YY.. ...FF......YYYY. ..FFF.WWWW..YY.. ..FF.WWWWWW.YY.. .....WW..WW.Y... ....WW....WWY... ....WWWWWWYY....
    ....WWWWYYWW..F. ....WWYY.....FF. ..YYYWW..WW.FF.. .YY..WWWWWW.F... YY....WWWW...... YYYYY........... ................ ................`)),
  pool: rows(`
    KKKKKKKKKKKKKKKK KWWWWWWWWWWWWWDK KGNNNNNNNGGGGEDK KDDDDDDDDDDDDDDK KKKKKKKKKKKKKKKK KWWWWWWWWWWWWWDK KGNNNNNNNGGGGEDK KDDDDDDDDDDDDDDK
    KKKKKKKKKKKKKKKK KWWWWWWWWWWWWWDK KGNNNNNNNGGGGEDK KDDDDDDDDDDDDDDK KKKKKKKKKKKKKKKK ................ ................ ................`),
  programs: rows(`
    ................ KKKKKKKKKKKKKKKK KNNNNNNNNNNNNNNK KNNNNNNNNNNGNGNK KWWWWWWWWWWWWWWK KWSSSSWWQQQQWWWK KWSSSSWWQQQQWWWK KWSSSSWWQQQQWWWK
    KWWWWWWWWWWWWWWK KWRRRRWWFFFFWWWK KWRRRRWWFFFFWWWK KWRRRRWWFFFFWWWK KWWWWWWWWWWWWWWK KKKKKKKKKKKKKKKK ................ ................`),
  logoff: rows(`
    ....KKKKKKKKKK.. ....KVVVVVVVVK.. ....KVUUUUUUVK.. ....KVUUUUUUVK.. ....KVUUUUUUVK.. ..K.KVUUUUUUVK.. ..KKKVVVVVVVVK.. KKKEKKVVVVVYVK..
    KEEEEEKUUUUYVK.. KKKEKKUUUUUUVK.. ..KKKVUUUUUUVK.. ..K.KVUUUUUUVK.. ....KVUUUUUUVK.. ....KVVVVVVVVK.. ....KKKKKKKKKK.. ................`),
  info: over(disc('W'), rows('..BB. ..BB. ..... .BBB. ..BB. ..BB. ..BB. ..BB. .BBBB'), 5, 3),
  agent: rows(`
    .......KK....... .......KK....... .......KK....... ..KKKKKKKKKKKK.. ..KWWWWWWWWWWK.. .KKWGGGGGGGGDKK. KGKWGNNGGNNGDKGK KGKWGNCGGNCGDKGK
    KGKWGGGGGGGGDKGK .KKWGGKKKKGGDKK. ..KDDDDDDDDDDK.. ..KKKKKKKKKKKK.. .....KGGGGK..... ..KKKKKKKKKKKK.. ..KWWWWWWWWEWK.. ..KKKKKKKKKKKK..`),
  messages: rows(`
    .KKKKKKKKK...... KYYYYYYYYYK..... KYYYYYYYYYK..... KYOOOOOOYYK..... KYYYYKKKKKKKKKK. KYOOKWWWWWWWWWWK KYYYKWWWWWWWWWWK KYYYKWNNNNNNNNWK
    .KYKKWWWWWWWWWWK .KYKKWNNNNNNNNWK .KK.KWWWWWWWWWWK .K..KWNNNNNWWWWK .....KKKKKKWWKK. ...........KWK.. ............KK.. .............K..`),
  hourglass: rows(`
    ................ ...KKKKKKKKKK... ...KGGGGGGGGK... ....KWWWWWWK.... ....KWWWWWWK.... ....KWOOOOWK.... .....KWOOWK..... ......KOOK......
    ......KWOK...... .....KWOWWK..... ....KWWOWWWK.... ....KWWOOWWK.... ....KWOOOOWK.... ...KGGGGGGGGK... ...KKKKKKKKKK... ................`),
  question: over(disc('W'), rows('.BBBB. BB..BB BB..BB ....BB ...BB. ..BB.. ..BB.. ...... ..BB.. ..BB..'), 5, 3),
  warning: rows(`
    .......KK....... ......KYYK...... ......KYYK...... .....KYYYYK..... .....KYKKYK..... ....KYYKKYYK.... ....KYYKKYYK.... ...KYYYKKYYYK...
    ...KYYYKKYYYK... ..KYYYYKKYYYYK.. ..KYYYYYYYYYYK.. .KYYYYYKKYYYYYK. .KYYYYYKKYYYYYK. KYYYYYYYYYYYYYYK KOOOOOOOOOOOOOOK .KKKKKKKKKKKKKK.`),
  error: over(disc('R'), rows('WW....WW WWW..WWW .WWWWWW. ..WWWW.. ..WWWW.. .WWWWWW. WWW..WWW WW....WW'), 4, 4),
  user: rows(`
    .....KKKKKK..... ....KUUUUUUK.... ...KUUUUUUUUK... ...KUHHHHHHUK... ...KUHHHHHHUK... ...KHHKHHKHHK... ...KHHHHHHHHK... ....KHHHHHHK....
    .....KHHHHK..... ...KKKWHHWKKK... ..KBBBWWWWBBBK.. .KBBBBBWWBBBBBK. KBBBBBBWWBBBBBBK KBBKBBBBBBBBKBBK KBBKBBBBBBBBKBBK KKKKKKKKKKKKKKKK`),
  backup: over(drive, rows('KKKKKKKKK. KNWWWNWNNK KNWWWNWNNK KNNNNNNNNK KNWWWWWWNK KNWDDDDWNK KNWWWWWWNK KKKKKKKKKK'), 3, 0),
  newApps: newer(crate), newSystem: newer(gear), newSecurity: newer(shield),
}

/** One path for each colour, made of runs of pixels. */
function draw(grid: string[]) {
  const runs: Record<string, string> = {}
  grid.forEach((row, y) => { for (const m of row.matchAll(/([A-Z])\1*/g)) runs[m[1]!] = `${runs[m[1]!] ?? ''}M${m.index} ${y}h${m[0].length}v1h-${m[0].length}z` })
  return Object.entries(runs).map(([c, d]) => `<path fill="${colours[c]}" d="${d}"/>`).join('')
}
export const icons16: Record<string, string> = {
  ...Object.fromEntries(Object.entries(art).map(([k, g]) => [k, draw(g)])),
  logo: logo16, newSelf: `${logo16}<g transform="translate(7 7)">${draw(mark)}</g>`,
}
