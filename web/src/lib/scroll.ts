/** Scrolls to where a page was before. Its content may still be loading, so this keeps trying for a moment. */
export function scrollBack(el: HTMLElement, top: number) {
  const end = Date.now() + 2000
  let last = -1
  const step = () => {
    if (last >= 0 && Math.abs(el.scrollTop - last) > 1) return // the user scrolls
    el.scrollTop = top
    last = el.scrollTop
    if (Math.abs(last - top) > 1 && Date.now() < end) setTimeout(step, 50)
  }
  step()
}
