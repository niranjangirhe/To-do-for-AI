// How the online list and its copy on this computer are synced. The server
// writes the sentences, so all apps say the same (GET /api/v1/sync).

import { useEffect, useState } from 'react'
import { useActions } from './actions'
import { discardChange, downloadAgain, errorText, getSync, restoreChange, retryChange, syncNow, type SyncChange, type SyncState } from './api'
import { Dialog } from './bits'
import { ago } from './format'
import { Icon, type IconName } from './icons'
import { useLive } from './live'

/** Undefined until known, and for a list that is only on this computer. */
export function useSync(): [SyncState | undefined, (s: SyncState) => void] {
  const { syncTick, live } = useLive()
  const [state, setState] = useState<SyncState>()
  useEffect(() => {
    let stale = false
    getSync().then(
      (s) => !stale && setState(s),
      () => {}, // the banner above says when the server is away
    )
    return () => {
      stale = true
    }
  }, [syncTick, live])
  return [state?.on ? state : undefined, setState]
}

export const needsYouLine = (n: number) => (n === 1 ? '1 change needs you' : `${n} changes need you`)

const trouble = (s: SyncState) => s.needs_you.length > 0 || ['update', 'problem', 'direct'].includes(s.state)

/** The whole list can only be fetched again when nothing waits here. */
const canDownload = (s: SyncState) => s.waiting === 0 && ['synced', 'problem'].includes(s.state)

/** For the menu: also when all is well. */
export function SyncWords() {
  const [sync] = useSync()
  if (!sync) return null
  return <span className="menu-sync">{sync.needs_you.length ? needsYouLine(sync.needs_you.length) : sync.line || 'Synced'}</span>
}

/** Says so when changes aren't online, or need the person. */
export function SyncBanner() {
  const { problem } = useLive()
  const { show } = useActions()
  const [sync] = useSync()
  // Changes that are on their way only show in the menu: the page would jump.
  if (!sync || problem || (!trouble(sync) && !['offline', 'first'].includes(sync.state))) return null
  const icon: IconName = trouble(sync) ? 'needs' : sync.state === 'offline' ? 'offline' : 'info'
  return (
    <div className={trouble(sync) ? 'banner' : 'banner calm'} role="status">
      <Icon name={icon} />
      <p>{sync.needs_you.length ? `${needsYouLine(sync.needs_you.length)}.` : sync.line}</p>
      <button type="button" className="button" onClick={() => show({ kind: 'sync' })}>
        {sync.needs_you.length ? 'Look at it' : 'Details'}
      </button>
    </div>
  )
}

export function SyncDialog() {
  const { show } = useActions()
  const { refresh } = useLive()
  const [sync, setSync] = useSync()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  const run = async (work: () => Promise<SyncState>) => {
    if (busy) return
    setBusy(true)
    setError(undefined)
    try {
      setSync(await work())
      refresh()
    } catch (e) {
      setError(errorText(e))
    }
    setBusy(false)
  }

  return (
    <Dialog label="Sync" onClose={() => show(undefined)}>
      <div className="form">
        <div className="form-body">
          <h2>Sync</h2>
          {sync && (
            <>
              <p>
                {sync.line || (sync.synced_at ? `Synced ${ago(sync.synced_at).replace(/^Just/, 'just')}.` : 'Syncing…')}{' '}
                {sync.problem ?? 'Your list is also on the computer that shows this page, so it works without a connection.'}
              </p>
              {sync.needs_you.map((c) => (
                <Change key={c.id} change={c} busy={busy} run={run} />
              ))}
            </>
          )}
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
        <div className="form-buttons">
          {sync && sync.state !== 'direct' && (
            <>
              <button
                type="button"
                className="button apart"
                aria-disabled={busy || !canDownload(sync)}
                title={
                  sync.waiting
                    ? 'Possible when all changes are online'
                    : 'Gets the whole list anew, in case something looks wrong'
                }
                onClick={() => canDownload(sync) && run(downloadAgain)}
              >
                Download again
              </button>
              <button type="button" className="button" aria-disabled={busy} onClick={() => run(syncNow)}>
                Sync now
              </button>
            </>
          )}
          <button
            type="button"
            className={sync?.needs_you.length ? 'button' : 'button primary'}
            data-first
            onClick={() => show(undefined)}
          >
            Close
          </button>
        </div>
      </div>
    </Dialog>
  )
}

function Change({ change: c, busy, run }: { change: SyncChange; busy: boolean; run: (w: () => Promise<SyncState>) => void }) {
  const [sure, setSure] = useState(false)
  return (
    <section className="sync-change">
      {c.title && <h3>{c.title}</h3>}
      <p className="muted">{c.message}</p>
      <ul>
        {c.changes.map((m, i) => (
          <li key={i}>
            {m.what} <time dateTime={m.at}>· {ago(m.at)}</time>
            {m.text && <blockquote>{m.text}</blockquote>}
          </li>
        ))}
      </ul>
      {sure ? (
        <div className="buttons">
          <p>What you wrote on this computer is lost. This can’t be undone.</p>
          <button type="button" className="button" onClick={() => setSure(false)}>
            Keep it
          </button>
          <button type="button" className="button danger" aria-disabled={busy} onClick={() => run(() => discardChange(c.id))}>
            Discard
          </button>
        </div>
      ) : (
        <div className="buttons">
          {c.can_restore && (
            <button type="button" className="button primary" aria-disabled={busy} onClick={() => run(() => restoreChange(c.id))}>
              Restore
            </button>
          )}
          {c.can_try_again && (
            <button type="button" className="button primary" aria-disabled={busy} onClick={() => run(() => retryChange(c.id))}>
              Try again
            </button>
          )}
          <button type="button" className="button" onClick={() => setSure(true)}>
            Discard…
          </button>
        </div>
      )}
    </section>
  )
}
