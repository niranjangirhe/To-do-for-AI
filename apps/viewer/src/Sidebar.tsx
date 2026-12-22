import { Link, useSearch } from 'wouter'
import { getActivity, listProjects } from './api'
import { AuthorName } from './bits'
import { ago } from './format'
import { useLive, useLoad } from './live'
import { useAdvanced } from './mode'

export function Sidebar() {
  const params = new URLSearchParams(useSearch())
  const projects = useLoad(listProjects, [])
  const activity = useLoad(() => getActivity({ limit: 15 }), [])
  const { fresh } = useLive()
  const advanced = useAdvanced()
  const active = (key: string, value?: string) => params.get(key) === (value ?? null)

  return (
    <aside className="sidebar">
      <nav>
        <Link href="/" className={!params.get('kind') && !params.get('project') ? 'active' : ''}>
          All items
        </Link>
        {advanced && (
          <Link href="/?kind=handoff" className={active('kind', 'handoff') ? 'active' : ''}>
            Handoffs
          </Link>
        )}
      </nav>

      <h3>Projects</h3>
      <nav>
        {projects.data?.length === 0 && <p className="muted small">None yet</p>}
        {projects.data?.map((p) => (
          <Link
            key={p.id}
            href={`/?project=${p.id}`}
            className={active('project', p.id) ? 'active' : ''}
            title={p.git_remote}
          >
            {p.name}
          </Link>
        ))}
      </nav>

      {advanced && (
        <>
          <h3>Activity</h3>
          <ol className="activity">
            {activity.data?.length === 0 && <li className="muted small">Nothing yet</li>}
            {activity.data?.map((a, i) => (
              <li key={`${a.item_id}-${a.at}-${i}`} className={fresh.has(a.item_id) && i < 3 ? 'fresh' : ''}>
                <Link href={`/items/${a.item_id}`}>
                  <AuthorName author={a.author} showChat={false} />{' '}
                  <span className="muted">{a.type === 'context' ? `edited context (v${a.version})` : a.step}</span>
                  {a.author.session_name && (
                    <span className="activity-chat muted small" title={a.author.session_id}>
                      in {a.author.session_name}
                    </span>
                  )}
                  <span className="activity-title">{a.item_title}</span>
                  <span className="muted small">{ago(a.at)}</span>
                </Link>
              </li>
            ))}
          </ol>
        </>
      )}
    </aside>
  )
}
