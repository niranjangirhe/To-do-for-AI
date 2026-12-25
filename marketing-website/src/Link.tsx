import type { AnchorHTMLAttributes, MouseEvent } from 'react'
import { currentPath, href, navigate } from './router'

type LinkProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href'> & { to: string }

export function Link({ to, onClick, ...rest }: LinkProps) {
  const target = href(to)
  const follow = (event: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(event)
    if (event.defaultPrevented || event.button !== 0) return
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    const [path] = to.split('#')
    // A place on the page we are already on: the browser scrolls there itself.
    if (path === currentPath() && to.includes('#')) return
    event.preventDefault()
    navigate(to)
  }
  return <a href={target} onClick={follow} {...rest} />
}
