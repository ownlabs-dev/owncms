import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { clearQuery, navigateTo, useSearchParams } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { AddSiteDialog } from './AddSiteDialog.tsx'
import { createSite, listSites, sitesKey } from './api.ts'
import { languageName, siteHref } from './rules.ts'
import { SiteFace } from './SiteFace.tsx'
import type { NewSite, Site } from './types.ts'

function SiteRow({ site }: { site: Site }) {
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title site-name-cell">
          <SiteFace site={site} />
          <a href={siteHref(site.key)}>{site.name}</a>
        </h3>
        <ul className="record-facts">
          <li>{site.languages.map((tag) => languageName(tag)).join(', ')}</li>
          <li>
            {site.public ? (
              <StatusBadge tone="positive">Anyone may read</StatusBadge>
            ) : (
              <StatusBadge tone="neutral">Only with a key</StatusBadge>
            )}
          </li>
        </ul>
      </div>
    </li>
  )
}

export function SitesList() {
  const { user } = useSession()
  const sites = useQuery({ queryKey: sitesKey, queryFn: listSites })
  const query = useSearchParams()
  const mayAdd = user.role === 'admin' && user.all_sites
  const [adding, setAdding] = useState(false)
  const create = useMutation({ mutationFn: createSite })
  usePageTitle(AREA.sites)

  // #/sites?new=1 (the rail's Add) opens the dialog; closing it drops the query.
  const wantsNew = query.has('new')

  function setOpen(open: boolean) {
    setAdding(open)
    if (!open && wantsNew) clearQuery()
  }

  async function add(site: NewSite) {
    const created = await create.mutateAsync(site)
    setAdding(false)
    clearQuery()
    toast.success(`${created.name} was added.`)
    navigateTo(siteHref(created.key))
  }

  const addButton = mayAdd ? (
    <Button data-variant="solid" onClick={() => setAdding(true)}>
      {ADD.site}
    </Button>
  ) : null

  return (
    <>
      <PageHeader
        title={AREA.sites}
        description="The websites whose content is written here."
        actions={sites.status === 'success' && sites.data.length > 0 ? addButton : null}
      />
      {sites.status === 'pending' ? <LoadingState label="Loading the sites…" /> : null}
      {sites.status === 'error' ? (
        <ErrorState title="Couldn't load the sites" message={errorMessage(sites.error)} onRetry={() => sites.refetch()} />
      ) : null}
      {sites.status === 'success' && sites.data.length === 0 ? (
        <EmptyState
          title="No sites yet"
          description={
            mayAdd
              ? 'Add a site for each website whose content should be written here.'
              : "You don't work on any site yet. An administrator can add you to one."
          }
          action={addButton}
        />
      ) : null}
      {sites.status === 'success' && sites.data.length > 0 ? (
        <Section title={user.all_sites ? 'All sites' : 'Your sites'}>
          <ul className="record-list" aria-label="Sites">
            {sites.data.map((site) => (
              <SiteRow key={site.id} site={site} />
            ))}
          </ul>
        </Section>
      ) : null}
      <AddSiteDialog open={mayAdd && (adding || wantsNew)} onOpenChange={setOpen} onSubmit={add} />
    </>
  )
}
