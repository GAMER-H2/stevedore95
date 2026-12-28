/**
 * Takes the desktop apart, or puts it back together. Each step has a time in ms and what then happens. A number hides
 * a part of the desktop (win95.css): 1 the windows, 2 also the taskbar and the icons.
 */
export function steps(list: [at: number, step: number | (() => void)][]): () => void {
  const app = document.getElementById('app')!
  const timers = list.map(([at, step]) => setTimeout(() => (typeof step === 'number' ? (app.dataset.hidden = String(step)) : step()), at))
  return () => {
    timers.forEach(clearTimeout)
    delete app.dataset.hidden
  }
}
