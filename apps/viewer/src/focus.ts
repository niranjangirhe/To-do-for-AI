// Opening a to-do with the keyboard moves the focus into it. It may still be
// loading then, so the list only asks, and the to-do takes it when it's there.

let wanted = false

export const focusWhenOpen = () => {
  wanted = true
}

export function takeFocus(el: HTMLElement | null) {
  if (!wanted || !el) return
  wanted = false
  el.focus({ preventScroll: true })
}

/** Closing it gives the focus back to its card. */
export function focusCard(id: string) {
  window.setTimeout(() =>
    document.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"] .card-link`)?.focus({ preventScroll: true }),
  )
}
