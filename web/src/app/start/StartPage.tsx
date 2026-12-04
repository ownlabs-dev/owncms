import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { PageHeader, Section } from '../../shared/ui/index.ts'
import './start.css'

// The start page: a welcome, how AI assistants connect, and what comes next.
export function StartPage() {
  const { user } = useSession()
  usePageTitle('Start')
  return (
    <>
      <PageHeader title="Welcome to OwnCMS" description={`Signed in as ${user.email}.`} />
      <Section title="Let an AI assistant help">
        <p className="start-text">
          AI assistants such as Claude or ChatGPT can work in OwnCMS with your rights: they see and change what
          you may see and change, and every change they make is recorded under the name you give them.
        </p>
        <ol className="start-steps">
          <li>
            Add an access token under <a href={hrefFor('tokens')}>{AREA.tokens}</a> and give it the name of the
            assistant that uses it.
          </li>
          <li>
            In the assistant, add a connection to <code>{window.location.origin}/api/mcp</code> and paste the token.
          </li>
          {/* The activity log is for administrators of all sites only. */}
          {user.role === 'admin' && user.all_sites ? (
            <li>
              Follow what it did under <a href={hrefFor('activity')}>{AREA.activity}</a>.
            </li>
          ) : null}
        </ol>
      </Section>
      <Section title="Coming next">
        <ul className="start-list">
          <li>Kinds of content you describe yourself, such as pages, articles or products, with the fields they need.</li>
          <li>Drafts, publishing and every earlier version, to compare and bring back.</li>
          <li>Images and files, search, and notices to your website when something is published.</li>
        </ul>
      </Section>
    </>
  )
}
