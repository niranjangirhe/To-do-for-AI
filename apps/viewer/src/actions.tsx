// Everything a person can do to the list, and the messages about it.
//
// Changes show at once: `pending` holds what we expect an item to become, and
// `useStatus` lays it over what the server last sent until the server's own
// answer is at least as new.

import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from 'react'
import {
  addProgress,
  answerQuestion as sendAnswer,
  ApiError,
  completeItem,
  deleteItem,
  errorText,
  patchItem,
  SignedOutError,
  type Item,
  type Status,
} from './api'
import { writeClipboard } from './clipboard'
import { useLive } from './live'
import { DONE_NOTE, isClosed, promptFor } from './words'

interface Pending {
  status: Status | 'deleted'
  /** The change's own time, once the server has saved it. */
  savedAt?: number
}

export interface Toast {
  id: number
  text: string
  error?: boolean
  action?: { label: string; run: () => void; undo?: boolean }
}

/** The least we need to know to act on an item. */
export interface Target {
  id: string
  title: string
  status: Status
}

/** What is open on top of the page. */
export type Overlay =
  | { kind: 'new'; title?: string; projectId?: string }
  | { kind: 'edit'; id: string }
  | { kind: 'sync' }
  | { kind: 'delete'; item: Target }
  | { kind: 'copy'; text: string }
  | { kind: 'palette' }
  | { kind: 'keys' }

interface Actions {
  me: string
  toast?: Toast
  say: (text: string, action?: Toast['action']) => void
  closeToast: () => void
  overlay?: Overlay
  show: (o?: Overlay) => void
  /** Status as it will be once running changes are saved. */
  statusOf: (it: { id: string; status: Status; updated_at: string }) => Status | 'deleted'
  tick: (it: Target) => void
  copyPrompt: (id: string) => void
  copy: (text: string) => void
  /** Answers one question of an item. Throws if it failed. */
  answerQuestion: (itemId: string, questionId: string, text: string) => Promise<void>
  /**
   * For a blocked item without a question of its own: saves the answer as a
   * progress step and hands the item back. Throws if it failed.
   */
  answer: (id: string, text: string) => Promise<void>
  remove: (id: string) => Promise<void>
}

const ActionsContext = createContext<Actions>(null!)
export const useActions = () => useContext(ActionsContext)

let toastId = 0

export function ActionsProvider({ me, children }: { me: string; children: ReactNode }) {
  const { refresh, report } = useLive()
  const [toast, setToast] = useState<Toast>()
  const [overlay, show] = useState<Overlay>()
  const [pending, setPending] = useState<ReadonlyMap<string, Pending>>(new Map())
  // One change at a time per item, so Undo always lands after what it undoes.
  const queues = useRef(new Map<string, Promise<unknown>>())
  const unanswered = useRef(new Map<string, string>())

  const say = useCallback((text: string, action?: Toast['action']) => setToast({ id: ++toastId, text, action }), [])
  const fail = useCallback(
    (e: unknown) => setToast({ id: ++toastId, text: errorText(e), error: true }),
    [],
  )
  const closeToast = useCallback(() => setToast(undefined), [])

  const statusOf = useCallback<Actions['statusOf']>(
    (it) => {
      const p = pending.get(it.id)
      if (!p || (p.savedAt !== undefined && Date.parse(it.updated_at) >= p.savedAt)) return it.status
      return p.status
    },
    [pending],
  )

  const change = useCallback(
    (id: string, status: Status, save: () => Promise<Item>) => {
      const mine: Pending = { status }
      setPending((m) => new Map(m).set(id, mine))
      const settle = (p?: Pending) =>
        setPending((m) => {
          if (m.get(id) !== mine) return m // a later change took over
          const n = new Map(m)
          if (p) n.set(id, p)
          else n.delete(id)
          return n
        })
      const run = (queues.current.get(id) ?? Promise.resolve()).then(save).then(
        (it) => settle({ status, savedAt: Date.parse(it.updated_at) }),
        (e) => {
          settle()
          if (e instanceof SignedOutError) report(e)
          // Someone else finished it a moment earlier: that's what we wanted.
          if (!(e instanceof ApiError && /already done/.test(e.message))) fail(e)
        },
      )
      queues.current.set(id, run)
      void run.then(() => {
        if (queues.current.get(id) === run) queues.current.delete(id)
        refresh()
      })
    },
    [fail, refresh, report],
  )

  const tick = useCallback(
    (it: Target) => {
      const { id, status } = it
      const finish = () => change(id, 'done', () => completeItem(id, DONE_NOTE))
      const set = (s: Status) => change(id, s, () => patchItem(id, { status: s }))
      const undo = (run: () => void) => ({
        label: 'Undo',
        undo: true,
        run: () => {
          run()
          closeToast()
        },
      })
      if (isClosed(status)) {
        set('open')
        say('Moved back to your list', undo(() => (status === 'done' ? finish() : set(status))))
      } else {
        finish()
        say('Marked as done', undo(() => set(status)))
      }
    },
    [change, closeToast, say],
  )

  const copy = useCallback(
    (text: string) => {
      void writeClipboard(text).then((ok) => (ok ? say('Copied') : show({ kind: 'copy', text })))
    },
    [say],
  )
  const copyPrompt = useCallback((id: string) => copy(promptFor(id)), [copy])

  const answer = useCallback(
    async (id: string, text: string) => {
      // If only the second half failed, trying again mustn't answer twice.
      if (unanswered.current.get(id) !== text) {
        await addProgress(id, 'answer', text)
        unanswered.current.set(id, text)
      }
      await patchItem(id, { status: 'open' })
      unanswered.current.delete(id)
      refresh()
      say('Answer saved for the agent', { label: 'Copy prompt', run: () => copyPrompt(id) })
    },
    [copyPrompt, refresh, say],
  )

  const answerQuestion = useCallback(
    async (itemId: string, questionId: string, text: string) => {
      await sendAnswer(questionId, text)
      refresh()
      say('Answer saved for the agent', { label: 'Copy prompt', run: () => copyPrompt(itemId) })
    },
    [copyPrompt, refresh, say],
  )

  const remove = useCallback(
    async (id: string) => {
      await deleteItem(id)
      setPending((m) => new Map(m).set(id, { status: 'deleted' }))
      refresh()
      say('Deleted')
    },
    [refresh, say],
  )

  const value = useMemo(
    () => ({ me, toast, say, closeToast, overlay, show, statusOf, tick, copyPrompt, copy, answer, answerQuestion, remove }),
    [me, toast, say, closeToast, overlay, statusOf, tick, copyPrompt, copy, answer, answerQuestion, remove],
  )
  return <ActionsContext.Provider value={value}>{children}</ActionsContext.Provider>
}
