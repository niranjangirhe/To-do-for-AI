// Text someone is still writing. Kept for this browser tab, so closing a
// panel, a failed save or a reload never loses it.

const key = (name: string) => 'todo.draft.' + name

export function readDraft(name: string): string {
  try {
    return sessionStorage.getItem(key(name)) ?? ''
  } catch {
    return ''
  }
}

export function saveDraft(name: string, text: string) {
  try {
    if (text) sessionStorage.setItem(key(name), text)
    else sessionStorage.removeItem(key(name))
  } catch {
    // private mode, or full: it still lives in the field
  }
}
