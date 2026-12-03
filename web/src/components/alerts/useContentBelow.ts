import { useEffect, useState } from 'react'

/** Whether content lies under the bottom edge of a scrolling area, for the
 * rule above a fixed footer (the site's pattern, F-10 and F-11). Give it
 * the element from a callback ref: a dialog's body mounts after it opens. */
export function useContentBelow(el: HTMLElement | null): boolean {
  const [below, setBelow] = useState(false)
  useEffect(() => {
    if (!el) return
    const check = () => setBelow(el.scrollTop + el.clientHeight < el.scrollHeight - 1)
    check()
    el.addEventListener('scroll', check)
    const ro = new ResizeObserver(check)
    ro.observe(el)
    // Content that comes and goes (a kind's fields) changes the height too.
    const mo = new MutationObserver(check)
    mo.observe(el, { childList: true, subtree: true })
    return () => {
      el.removeEventListener('scroll', check)
      ro.disconnect()
      mo.disconnect()
    }
  }, [el])
  return below
}
