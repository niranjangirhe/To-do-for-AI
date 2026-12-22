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
