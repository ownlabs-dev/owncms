import { useQuery } from '../shared/query/index.ts'
import { hrefFor } from '../shared/routing/index.ts'
import { updatesQuery } from '../shared/updates/index.ts'

// A quiet line above every page when a new version is out, or while OwnCMS updates itself. Only for
// administrators of all sites (the Shell decides), and not on the Updates page itself, which says it all.
export function UpdateNotice({ onUpdatesPage }: { onUpdatesPage: boolean }) {
  const updates = useQuery({ ...updatesQuery, meta: { slow: true } })
  const info = updates.data
  if (!info || onUpdatesPage) return null
  const href = hrefFor('updates')
  if (info.in_progress && info.last) {
    return (
      <div className="update-notice" role="status">
        <span className="update-notice-dot" data-busy="" aria-hidden="true" />
        <span>Updating to version {info.last.version}. The administration may be away for a moment.</span>
        <a href={href}>Details</a>
      </div>
    )
  }
  if (!info.available || !info.latest) return null
  return (
    <div className="update-notice" role="status">
      <span className="update-notice-dot" aria-hidden="true" />
      <span>Version {info.latest.version} is available.</span>
      <a href={href}>See what’s new</a>
    </div>
  )
}
