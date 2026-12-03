import { useEffect, useState, type RefObject } from 'react'

/** Whether content lies under the bottom edge of a scrolling area, for the
 * rule above a fixed footer (the site's pattern, F-10 and F-11). */
export function useContentBelow(ref: RefObject<HTMLElement | null>, deps: unknown[]): boolean {
  const [below, setBelow] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const check = () => setBelow(el.scrollTop + el.clientHeight < el.scrollHeight - 1)
    check()
    el.addEventListener('scroll', check)
    const ro = new ResizeObserver(check)
    ro.observe(el)
    for (const child of Array.from(el.children)) ro.observe(child)
    return () => {
      el.removeEventListener('scroll', check)
      ro.disconnect()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)
  return below
}
