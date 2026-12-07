import type { ReactNode } from 'react'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { guideHref, hrefFor } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { PageHeader, Section } from '../../shared/ui/index.ts'
import './start.css'

// A page of the guide, opened next to the administration.
function Guide({ page, children }: { page: string; children: ReactNode }) {
  return (
    <a href={guideHref(page)} target="_blank" rel="noreferrer noopener">
      {children}
    </a>
  )
}

// The start page: a welcome, how AI assistants connect, what OwnCMS does and what comes later.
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
      <Section title="What you can do">
        <ul className="start-list">
          <li>
            Each website is a site under <a href={hrefFor('sites')}>{AREA.sites}</a>. Describe its kinds of content,
            such as pages, articles or products, with the fields they need (<Guide page="Content-Types">guide</Guide>),
            and write entries in every language of the site (<Guide page="Entries">guide</Guide>).
          </li>
          <li>Changes stay drafts until you publish them, and every earlier version can be compared and brought back.</li>
          <li>
            Images and files are kept with the site and made smaller for the website (
            <Guide page="Media">guide</Guide>); entries can be searched.
          </li>
          <li>
            Your website reads what is published from its own address (<Guide page="Reading-Content">guide</Guide>),
            and webhooks tell it when something changes (<Guide page="Webhooks">guide</Guide>).
          </li>
        </ul>
      </Section>
      <Section title="Coming later">
        <ul className="start-list">
          <li>OwnCMS shows your website itself, under your own domain.</li>
          <li>Invitations and requests to review by e-mail.</li>
          <li>AI assistants connect by signing in, without an access token.</li>
        </ul>
      </Section>
    </>
  )
}
