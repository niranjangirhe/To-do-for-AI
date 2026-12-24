import { useEffect, useRef, useState, type CSSProperties, type ElementType, type ReactNode } from 'react'

/**
 * Shows its content with a short rise the first time it scrolls into view.
 * The motion is all in CSS, inside "prefers-reduced-motion: no-preference",
 * so without it the content is simply there. `.in` also starts the drawings
 * inside (ticks, arrows), which is why it is set even when nothing fades.
 */
export function Reveal({
  as: Tag = 'div',
  className = '',
  delay = 0,
  children,
  ...rest
}: {
  as?: ElementType
  className?: string
  /** Milliseconds to wait, for things that arrive one after another. */
  delay?: number
  children: ReactNode
  id?: string
  'aria-labelledby'?: string
  'aria-label'?: string
}) {
  const ref = useRef<HTMLElement>(null)
  const [seen, setSeen] = useState(false)

  useEffect(() => {
    const el = ref.current
    if (!el || seen) return
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) setSeen(true)
      },
      { rootMargin: '0px 0px -12% 0px' },
    )
    observer.observe(el)
    return () => observer.disconnect()
  }, [seen])

  return (
    <Tag
      ref={ref}
      className={`reveal ${seen ? 'in' : ''} ${className}`}
      style={delay ? ({ '--delay': `${delay}ms` } as CSSProperties) : undefined}
      {...rest}
    >
      {children}
    </Tag>
  )
}
