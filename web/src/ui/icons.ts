// Hand-drawn 32x32 icons in the 16-colour Windows palette.
import { logo32 } from './logo'
const p = (fill: string, d: string) => `<path fill="${fill}" d="${d}"/>`
const K = '#000', W = '#fff', G = '#c0c0c0', D = '#808080', N = '#000080', B = '#0000ff', T = '#008080', C = '#00ffff', Y = '#ffff00', O = '#808000', R = '#ff0000', M = '#800000', E = '#00ff00', F = '#008000'

const folder = p(K, 'M2 7h1V6h10v1h1v2h15v1h1v17h-1v1H3v-1H2z') + p('#ffe680', 'M3 7h10v3h16v16H3z') + p(W, 'M3 7h9v1H4v18H3zM4 11h25v1H4z') + p(O, 'M28 12h1v15H4v-1h24z')
const page = p(K, 'M6 2h15l6 6v22H6z') + p(W, 'M7 3h13v6h6v20H7z') + p(G, 'M21 4l4 4h-4z')
const drive = p(K, 'M3 12h26v11H3z') + p(G, 'M4 13h24v9H4z') + p(W, 'M4 13h24v1H4zM4 13h1v9H4z') + p(D, 'M5 21h23v1H5zM27 14h1v8h-1z')
const screen = p(K, 'M4 3h24v19H4z') + p(G, 'M5 4h22v17H5z') + p(W, 'M5 4h22v1H5zM5 4h1v17H5z') + p(D, 'M7 6h18v13H7z')
const crate = p(K, 'M2 8h28v18H2z') + p('#4a90d9', 'M3 9h26v16H3z') + p('#9cc9f5', 'M3 9h26v1H3zM3 9h1v16H3z') + p('#1f5a99', 'M4 24h25v1H4zM28 10h1v15h-1zM8 12h1v11H8zM13 12h1v11h-1zM18 12h1v11h-1zM23 12h1v11h-1z')
const circle = (c: string) => p(K, 'M11 2h10v1h3v1h2v2h2v2h1v3h1v10h-1v3h-1v2h-2v2h-2v1h-3v1H11v-1H8v-1H6v-2H4v-2H3v-3H2V11h1V8h1V6h2V4h2V3h3z') + p(c, 'M11 3h10v1h3v2h2v2h2v3h1v10h-1v3h-2v2h-2v2h-3v1H11v-1H8v-2H6v-2H4v-3H3V11h1V8h2V6h2V4h3z')

const basket = p(K, 'M5 7h22v4h-1v5h-1v7h-1v7H8v-7H7v-7H6v-5H5z') + p(G, 'M6 8h20v2H6zM7 11h18v5h-1v7h-1v6H9v-6H8v-7H7z') + p(W, 'M6 8h20v1H6zM8 11h2v5h1v7h1v6H9v-6H8v-5z') + p(D, 'M7 10h19v1H7zM23 11h2v5h-1v7h-1v6h-2v-6h1v-7h1z') +
  p(F, 'M15 13h3v1h1v1h1v1h-3v-1h-1v1h-1v1h-2v-2h1v-1h1zM19 17h2v3h1v2h-1v2h-3v1h-1v-4h1v1h1v-2h-1v-1h1zM12 18h2v1h1v1h-1v2h2v2h-4v-1h-1v-3h1z')
const papers = p(K, 'M9 2h8v1h3V2h3v2h1v3H7V4h2z') + p(W, 'M10 3h6v4H8V5h2zM20 3h2v2h1v2h-6V4h3z') + p(D, 'M11 5h4v1h-4zM18 6h4v1h-4z')

/** An arrow to the left or right, line by line. */
const arrow = (right = false) => {
  const line = (y: number, from: number, to: number) => `M${right ? 32 - to : from} ${y}h${to - from}v1h${from - to}z`
  const each = (draw: (y: number, k: number, stem: boolean) => string) => Array.from({ length: 24 }, (_, i) => draw(i + 4, i < 12 ? 11 - i : i - 12, i > 6 && i < 17)).join('')
  return p(K, each((y, k, stem) => line(y, 3 + k, stem ? 29 : 16))) + p(T, each((y, k, stem) => (k > 10 ? '' : line(y, 4 + k, stem && k < 4 ? 28 : 15)))) +
    p(C, each((y, k) => (y > 15 || k > 10 ? '' : line(y, 4 + k, right ? 5 + k : Math.min(15, 6 + k)))) + line(12, 15, 28))
}

/** Marks an icon as having an update. */
const newer = p(K, 'M23 11l9 10v2h-4v9H18v-9h-4v-2z') + p(E, 'M23 14l7 8h-4v8h-6v-8h-4z')

const art = {
  computer: p(K, 'M5 3h22v17H5zM2 21h28v7H2z') + p(G, 'M6 4h20v15H6zM3 22h26v5H3z') + p(W, 'M6 4h20v1H6zM6 4h1v15H6zM3 22h26v1H3z') + p(D, 'M8 6h16v11H8z') + p(T, 'M9 7h14v9H9z') + p(K, 'M18 24h9v1h-9z') + p(E, 'M5 24h2v1H5z'),
  folder,
  archive: folder + p(K, 'M19 8h6v10h1v7h-8v-7h1z') + p(G, 'M20 8h4v10h-4zM19 19h6v5h-6z') + p(K, 'M20 9h2v1h-2zM22 11h2v1h-2zM20 13h2v1h-2zM22 15h2v1h-2zM21 20h2v3h-2z') + p(W, 'M19 19h6v1h-6z'),
  bin: basket,
  binFull: papers + basket,
  desktop: p(K, 'M3 5h26v22H3z') + p(T, 'M4 6h24v17H4z') + p(G, 'M4 23h24v3H4z') + p(W, 'M4 23h24v1H4zM7 8h4v4H7zM7 15h4v4H7z') + p(N, 'M8 9h2v2H8z') + p(Y, 'M8 16h2v2H8z') + p(D, 'M5 25h6v1H5zM22 25h5v1h-5z') + p(K, 'M12 24h1v2h-1zM21 24h1v2h-1z'),
  mines: p(K, 'M15 2h2v4h3v1h2v1h2v2h1v2h1v3h4v2h-4v3h-1v2h-1v2h-2v1h-2v1h-3v4h-2v-4h-3v-1h-2v-1H8v-2H7v-2H6v-3H2v-2h4v-3h1v-2h1V8h2V7h2V6h3zM6 5h2v1h1v2H7V7H6zM24 5h2v2h-1v1h-2V6h1zM7 24h2v2H8v1H6v-2h1zM23 24h2v1h1v2h-2v-1h-1z') + p(W, 'M11 10h4v1h-1v1h-1v1h-1v2h-1z') + p(D, 'M20 20h1v1h-1v1h-3v-1h2v-1z'),
  file: page + p(D, 'M10 12h12v1H10zM10 15h12v1H10zM10 18h12v1H10zM10 21h8v1h-8z'),
  unknown: page + p(N, 'M12 11h2v-1h4v1h2v1h1v4h-1v1h-1v1h-2v2h-3v-4h2v-1h1v-3h-2v2h-3v-2zM14 22h3v3h-3z'),
  calendar: p(K, 'M3 5h26v24H3z') + p(W, 'M4 11h24v17H4z') + p(R, 'M4 6h24v4H4z') + p(K, 'M8 3h2v5H8zM22 3h2v5h-2z') + p(G, 'M9 3h1v4H9zM23 3h1v4h-1z') + p(D, 'M7 13h3v3H7zM12 13h3v3h-3zM17 13h3v3h-3zM22 13h3v3h-3zM7 18h3v3H7zM12 18h3v3h-3zM22 18h3v3h-3zM7 23h3v3H7zM12 23h3v3h-3z') + p(N, 'M16 17h5v5h-5z'),
  notepad: p(K, 'M5 4h22v26H5z') + p(W, 'M6 6h20v23H6z') + p(C, 'M6 5h20v3H6z') + p(K, 'M8 2h2v4H8zM13 2h2v4h-2zM18 2h2v4h-2zM23 2h2v4h-2z') + p(N, 'M9 12h14v1H9zM9 16h14v1H9zM9 20h14v1H9zM9 24h8v1H9z'),
  film: p(K, 'M3 5h26v22H3z') + p(G, 'M9 8h14v16H9z') + p(W, 'M5 7h2v2H5zM5 12h2v2H5zM5 17h2v2H5zM5 22h2v2H5zM25 7h2v2h-2zM25 12h2v2h-2zM25 17h2v2h-2zM25 22h2v2h-2z') + p(N, 'M13 11h2v1h2v1h2v1h1v1h1v2h-1v1h-1v1h-2v1h-2v1h-2z'),
  sound: p(K, 'M4 11h7v-1h1V9h1V8h1V7h1V6h1V5h2v22h-2v-1h-1v-1h-1v-1h-1v-1h-1v-1h-1v-1H4z') + p('#ffe680', 'M5 12h7v-1h1v-1h1V9h1V8h1V7h1v18h-1v-1h-1v-1h-1v-1h-1v-1h-1v-1H5z') + p(O, 'M5 19h7v1h1v1h1v1h1v1h1v1h1v1h-1v-1h-1v-1h-1v-1h-1v-1h-1v-1H5z') + p(N, 'M20 12h1v1h1v6h-1v1h-1v-2h1v-4h-1zM23 9h1v1h1v2h1v8h-1v2h-1v1h-1v-2h1v-2h1v-6h-1v-2h-1z'),
  search: p(K, 'M8 3h8v1h2v1h1v1h1v2h1v8h-1v2l9 8v1h1v2h-1v1h-2v-1h-1l-8-9h-2v1H8v-1H6v-1H5v-1H4v-2H3V8h1V6h1V5h1V4h2z') + p('#c0ffff', 'M8 5h8v1h2v2h1v8h-1v2h-2v1H8v-1H6v-2H5V8h1V6h2z') + p(W, 'M8 6h4v1H9v1H8v1H7v3H6V8h1V7h1z') + p(O, 'M20 19l8 7v1h-1z'),
  pdf: page + p(R, 'M4 13h20v9H4z') + p(M, 'M4 21h20v1H4zM23 13h1v9h-1z') + p(W, 'M6 15h3v3H7v2H6zM7 16v1h1v-1zM11 15h2v1h1v3h-1v1h-2zM12 16v3h1v-3zM16 15h4v1h-3v1h2v1h-2v2h-1z') + p(D, 'M10 7h8v1h-8zM10 10h12v1H10zM10 25h12v1H10z'),
  picture: page + p(C, 'M9 11h14v14H9z') + p(Y, 'M18 13h3v3h-3z') + p(F, 'M9 21h3v-2h3v2h2v-1h3v2h3v3H9z') + p(K, 'M9 10h14v1H9zM9 25h14v1H9zM8 11h1v14H8zM23 11h1v14h-1z'),
  terminal: screen + p(K, 'M7 6h18v13H7zM10 22h12v4H10zM6 26h20v3H6z') + p(G, 'M11 22h10v4H11zM7 27h18v1H7z') + p(W, 'M9 9h1v1h1v1h1v1h-1v1h-1v1H9v-1h1v-1h1v-1h-1v-1H9zM13 14h5v1h-5z'),
  settings: p(K, 'M13 1h6v30h-6zM1 13h30v6H1zM4 7h3V4h5v24H7v-3H4v-5h24v5h-3v3h-5V4h5v3h3v5H4zM6 6h20v20H6z') + p(G, 'M14 2h4v28h-4zM2 14h28v4H2zM5 8h3V5h3v3h10V5h3v3h3v3h-3v10h3v3h-3v3h-3v-3H11v3H8v-3H5v-3h3V11H5z') + p(W, 'M14 2h1v6h-1zM2 14h6v1H2zM8 8h12v1H8zM8 8h1v12H8z') + p(D, 'M9 22h14v1H9zM22 9h1v14h-1z') + p(K, 'M13 11h6v2h2v6h-2v2h-6v-2h-2v-6h2z') + p(T, 'M14 12h4v2h2v4h-2v2h-4v-2h-2v-4h2z'),
  ie: circle('#1c64d8') + p(F, 'M6 7h5v3H8v4H5v-3h1zM20 5h4v3h-3zM23 20h4v3h-2v2h-3v-3h1zM9 24h4v3h-3z') + p(W, 'M12 9h8v2h2v2h1v5H12v2h2v1h5v-1h3v2h-2v2h-8v-2h-2v-2H9v-7h1v-2h2zM13 12v3h6v-2h-1v-1z') + p(Y, 'M3 23l3 1 8-3 11-9 3-5-2-2 4-1v3l-4 7-9 8-9 4H4l-2-1z'),
  disk: drive + p(E, 'M23 18h3v2h-3z') + p(K, 'M7 17h11v1H7z') + p(D, 'M7 18h11v1H7z'),
  pool: p(K, 'M3 3h26v8H3zM3 12h26v8H3zM3 21h26v8H3z') + p(G, 'M4 4h24v6H4zM4 13h24v6H4zM4 22h24v6H4z') + p(W, 'M4 4h24v1H4zM4 13h24v1H4zM4 22h24v1H4z') + p(E, 'M24 7h2v1h-2zM24 16h2v1h-2zM24 25h2v1h-2z') + p(N, 'M6 7h12v1H6zM6 16h12v1H6zM6 25h12v1H6z'),
  crate,
  monitor: screen + p(K, 'M7 6h18v13H7zM10 22h12v3H10zM6 25h20v3H6z') + p(G, 'M11 22h10v3H11zM7 26h18v1H7z') + p(E, 'M7 14h3v-2h2v-3h2v6h2v-4h2v2h2v-5h2v4h3v1h-4v-3h0v4h-4v-1h0v3h-4v-6h0v4h-2v1H7z'),
  viewer: screen + p(K, 'M7 6h18v13H7zM10 22h12v3H10zM6 25h20v3H6z') + p(G, 'M11 22h10v3H11zM7 26h18v1H7z') + p(T, 'M8 7h16v11H8z') + p(K, 'M10 8h12v9H10z') + p(W, 'M11 9h10v7H11z') + p(N, 'M11 9h10v2H11z') + p(R, 'M13 12h2v1h2v-1h2v1h-1v1h1v1h-2v-1h-2v1h-2v-1h1v-1h-1z'),
  programs: p(K, 'M3 5h26v22H3z') + p(G, 'M4 6h24v20H4z') + p(N, 'M5 7h22v3H5z') + p(W, 'M5 11h22v14H5z') + p('#4a90d9', 'M8 13h5v4H8z') + p(Y, 'M15 13h5v4h-5z') + p(R, 'M8 19h5v4H8z') + p(F, 'M15 19h5v4h-5z'),
  shutdown: screen + p(T, 'M7 6h18v13H7z') + p(K, 'M10 22h12v3H10zM6 25h20v3H6z') + p(G, 'M11 22h10v3H11zM7 26h18v1H7z') + p(Y, 'M15 7h2v5h-2zM12 9h2v1h-1v4h1v1h4v-1h1v-4h-1V9h2v1h1v4h-1v2h-1v1h-6v-1h-1v-2h-1v-4h1z'),
  logoff: p(K, 'M9 2h14v3h3v24H9z') + p('#c08040', 'M10 3h12v25H10z') + p('#804000', 'M12 5h8v9h-8zM12 16h8v10h-8z') + p(Y, 'M19 15h2v2h-2z') + p(K, 'M2 14h5v-3l5 5-5 5v-3H2z') + p(E, 'M3 15h5v-2l3 3-3 3v-2H3z'),
  info: circle(W) + p(B, 'M14 7h4v4h-4zM12 13h6v9h2v3h-8v-3h2v-6h-2z'),
  agent: p(K, 'M14 1h4v4h-1v3h9v14h-5v2h5v7H6v-7h5v-2H6V8h9V5h-1zM3 12h3v7H3zM26 12h3v7h-3z') + p(R, 'M15 2h2v2h-2z') + p(G, 'M7 9h18v12H7zM12 22h8v2h-8zM7 25h18v5H7zM4 13h2v5H4zM26 13h2v5h-2z') + p(W, 'M7 9h18v1H7zM7 9h1v12H7zM7 25h18v1H7zM7 25h1v5H7zM4 13h2v1H4zM26 13h2v1h-2z') + p(D, 'M8 20h17v1H8zM24 10h1v11h-1zM24 26h1v4h-1z') + p(N, 'M10 12h4v4h-4zM18 12h4v4h-4z') + p(C, 'M11 13h2v2h-2zM19 13h2v2h-2z') + p(K, 'M12 18h8v1h-8zM10 27h4v1h-4z') + p(E, 'M19 27h2v2h-2z'),
  messages: p(K, 'M4 2h17v1h1v1h1v11h-1v1h-1v1h-9v1h-1v1h-1v1h-1v1H8v1H6v-5H4v-1H3v-1H2V4h1V3h1z') + p(Y, 'M4 3h17v1h1v11h-1v1H11v1h-1v1H9v1H8v1H7v-4H4v-1H3V4h1z') + p(O, 'M5 7h13v1H5zM5 10h5v1H5z') + p(K, 'M11 11h17v1h1v1h1v12h-1v1h-1v1h-2v4h-1v-1h-1v-1h-1v-1h-1v-1H11v-1h-1v-1H9V13h1v-1h1z') + p(W, 'M11 12h17v1h1v12h-1v1h-3v3h-1v-1h-1v-1h-1v-1H11v-1h-1V13h1z') + p(N, 'M13 15h13v1H13zM13 18h13v1H13zM13 21h9v1h-9z'),
  hourglass: p(K, 'M7 2h18v4h-2v5h-2v2h-2v2h-1v2h1v2h2v2h2v5h2v4H7v-4h2v-5h2v-2h2v-2h1v-2h-1v-2h-2v-2H9V6H7z') + p(G, 'M8 3h16v2H8zM8 27h16v2H8z') + p(W, 'M10 6h12v5h-2v2h-2v2h-1v2h1v2h2v2h2v5H10v-5h2v-2h2v-2h1v-2h-1v-2h-2v-2h-2z') + p(O, 'M12 9h8v2h-2v2h-1v1h-2v-1h-1v-2h-2zM15 16h2v2h-2zM14 21h4v1h2v2h2v2H10v-2h2v-2h2z'),
  question: circle(W) + p(B, 'M12 7h8v2h2v5h-2v2h-2v3h-4v-5h2v-2h2v-3h-4v3h-4V9h2zM14 21h4v4h-4z'),
  warning: p(K, 'M15 2h2v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v3H3v-3h1v-2h1v-2h1v-2h1v-2h1v-2h1v-2h1v-2h1v-2h1V8h1V6h1V4h1z') + p(Y, 'M15 5h2v3h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2h1v2H6v-2h1v-2h1v-2h1v-2h1v-2h1v-2h1v-2h1v-2h1V8h1z') + p(K, 'M14 11h4v8h-4zM14 21h4v3h-4z'),
  error: circle(R) + p(W, 'M9 8h2v1h1v1h1v1h1v1h1v1h2v-1h1v-1h1v-1h1V9h1V8h2v2h-1v1h-1v1h-1v1h-1v1h-1v3h1v1h1v1h1v1h1v1h1v2h-2v-1h-1v-1h-1v-1h-1v-1h-1v-1h-2v1h-1v1h-1v1h-1v1h-1v1H9v-2h1v-1h1v-1h1v-1h1v-1h1v-3h-1v-1h-1v-1h-1v-1h-1v-1H9z'),
  tasks: screen + p(K, 'M7 6h18v13H7zM10 22h12v3H10zM6 25h20v3H6z') + p(G, 'M11 22h10v3H11zM7 26h18v1H7z') + p(E, 'M9 13h3v5H9zM13 9h3v9h-3zM17 11h3v7h-3zM21 15h3v3h-3z'),
  user: p(K, 'M12 3h8v1h2v2h1v7h-1v2h-2v2h5v1h2v2h1v9H4v-9h1v-2h2v-1h5v-2h-2v-2H9V6h1V4h2z') + p('#ffcc99', 'M12 6h9v7h-1v2h-2v2h-4v-2h-2v-2h-1V8h1z') + p('#804000', 'M12 4h8v1h2v3h-1V7h-8v1h-1v3h-1V6h1z') + p(B, 'M7 19h5l4 4 4-4h5v2h1v7H6v-7h1z') + p(W, 'M13 18h6l-3 4z'),
  share: folder + p(K, 'M9 21h14v3h-4v2h9v3H4v-3h9v-2H9z') + p('#00c0c0', 'M5 27h22v1H5zM14 24h4v3h-4zM10 22h12v1H10z'),
  backup: drive + p(K, 'M8 3h12l4 4v11H8z') + p(N, 'M9 4h10l4 4v9H9z') + p(W, 'M11 11h10v6H11zM12 4h6v4h-6z') + p(D, 'M12 13h8v1h-8zM12 15h8v1h-8z') + p(K, 'M15 5h2v2h-2z') + p(E, 'M23 18h3v2h-3z'),
  shield: p(K, 'M15 2h2v1h3v1h4v1h4v13h-1v3h-1v2h-1v2h-2v2h-2v1h-2v1h-2v1h-2v-1h-2v-1h-2v-1H9v-2H7v-2H6v-2H5v-3H4V5h4V4h4V3h3z') + p('#4a90d9', 'M16 4v24h-1v-1h-2v-1h-2v-1h-1v-2H8v-2H7v-3H5V6h4V5h4V4z') + p(W, 'M16 4h3v1h4v1h4v12h-2v3h-1v2h-2v2h-1v1h-2v1h-2v1h-1z') + p(E, 'M10 14h3v3h2v-2h2v-2h2v-2h3v3h-2v2h-2v2h-2v2h-3v-2h-1v-2h-2z'),
  update: screen + p(T, 'M7 6h18v13H7z') + p(K, 'M10 22h12v3H10zM6 25h20v3H6z') + p(G, 'M11 22h10v3H11zM7 26h18v1H7z') + p(Y, 'M15 7h2v1h1v1h1v1h1v1h1v2h-3v5h-4v-5h-3v-2h1v-1h1V9h1V8h1z'),
  updated: screen + p(T, 'M7 6h18v13H7z') + p(K, 'M10 22h12v3H10zM6 25h20v3H6z') + p(G, 'M11 22h10v3H11zM7 26h18v1H7z') + p(E, 'M9 11h3v2h2v2h2v-2h2v-2h2V9h3v3h-2v2h-2v2h-2v2h-3v-2h-2v-2H9z'),
  newSelf: logo32 + newer,
  logo: logo32,
  installer: p(K, 'M3 9h20v19H3z') + p(G, 'M4 10h18v17H4z') + p(W, 'M4 10h18v1H4zM4 10h1v17H4z') + p(N, 'M6 12h14v3H6z') + p(D, 'M6 17h14v1H6zM6 20h9v1H6z') + p(K, 'M21 2h5v7h4v2h-1v1h-1v1h-1v1h-1v1h-1v1h-3v-1h-1v-1h-1v-1h-1v-1h-1v-1h-1V9h4z') + p(Y, 'M22 3h3v7h3v1h-1v1h-1v1h-1v1h-1v1h-1v-1h-1v-1h-1v-1h-1v-1h-1v-1h3z'),
  up: folder + p(F, 'M16 13l6 6h-4v5h-4v-5h-4z'),
  back: arrow(),
  forward: arrow(true),
  wizard: p(K, 'M2 9h22v20H2z') + p(G, 'M3 10h20v18H3z') + p(W, 'M3 10h20v1H3zM3 10h1v18H3z') + p(N, 'M4 11h18v4H4z') + p(D, 'M6 25h9v1H6z') + p(K, 'M8 23h2v-2h2v-2h2v-2h2v-2h2v-2h2v-2h3v3h-2v2h-2v2h-2v2h-2v2h-2v2h-2v2H8z') + p(M, 'M9 23h1v-1h2v-2h2v-2h2v-2h2v-2h2v-2h2v1h-2v2h-2v2h-2v2h-2v2h-2v2H9z') + p(Y, 'M25 1h2v4h4v2h-4v4h-2V7h-4V5h4zM18 2h1v2h2v1h-2v2h-1V5h-2V4h2zM29 13h1v2h2v1h-2v2h-1v-2h-2v-1h2z'),
  network: p(K, 'M2 2h15v13H2zM15 14h15v13H15zM6 15h7v2H6zM19 27h7v2h-7z') + p(G, 'M3 3h13v11H3zM16 15h13v11H16z') + p(W, 'M3 3h13v1H3zM3 3h1v11H3zM16 15h13v1H16zM16 15h1v11h-1z') + p(T, 'M5 5h9v7H5zM18 17h9v7h-9z') + p(K, 'M8 17h2v6h5v2H8z') + p(Y, 'M8 17h1v7h6v1H8z') + p(E, 'M13 12h1v1h-1zM26 24h1v1h-1z'),
  link: p(K, 'M0 20h12v12H0z') + p(W, 'M1 21h10v10H1z') + p(K, 'M4 22h6v6H9v-3H8v1H7v1H6v3H3v-3h1v-2h1v-1h1v-1H4z'),
}

const all = { ...art, newApps: art.crate + newer, newSystem: art.settings + newer, newSecurity: art.shield + newer }
export type IconName = keyof typeof all
export const icons: Record<IconName, string> = all
