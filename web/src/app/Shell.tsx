import { Drawer, DrawerBackdrop, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer'
import { useEffect, useMemo, useRef, useState } from 'react'
import { modules } from '../modules/registry.ts'
import { listSites, listTypes, sitesKey, typesKey } from '../modules/sites/index.ts'
import { useQuery } from '../shared/query/index.ts'
import { useCurrentPageTitle, useMediaQuery, usePageTitle } from '../shared/hooks/index.ts'
import { hrefFor, useRoute } from '../shared/routing/index.ts'
import { useSession } from '../shared/session/index.ts'
import { EmptyState, MenuIcon } from '../shared/ui/index.ts'
import { Brand } from './Brand.tsx'
import { ChangePasswordDialog } from './ChangePasswordDialog.tsx'
import { UpdateNotice } from './UpdateNotice.tsx'
import { lazyPage } from './lazyPage.ts'
import { moduleFor, modulesFor, navRows } from './modules.ts'
import { ModulePage, PageFrame } from './ModulePage.tsx'
import { ALL, currentRow, selectTile, siteRows } from './sidebar/selection.ts'
import { Sidebar, type SidebarProps } from './sidebar/Sidebar.tsx'
import './sidebar/sidebar.css'

// The start page at #/.
const StartPage = lazyPage<object>(() => import('./start/StartPage.tsx').then((page) => page.StartPage))

// After a page is opened, focus goes to its heading, so a screen reader starts there. A page whose
// code or data still loads has none yet (or still shows the previous page's for a moment): the main
// area holds focus until the heading appears, and focus follows when the heading is replaced, until
// the person moves it themselves.
function focusHeading(main: HTMLElement): () => void {
  const place = () => {
    const active = document.activeElement
    if (active !== main && active !== document.body && active !== null) return
    const heading = main.querySelector<HTMLElement>('h1')
    if (heading && !heading.hasAttribute('tabindex')) heading.tabIndex = -1
    if (heading) heading.focus({ preventScroll: true })
    else main.focus({ preventScroll: true })
  }
  main.focus({ preventScroll: true })
  place()
  const observer = new MutationObserver(place)
  observer.observe(main, { childList: true, subtree: true })
  const timer = window.setTimeout(() => observer.disconnect(), 5000)
  return () => {
    observer.disconnect()
    window.clearTimeout(timer)
  }
}

function NotFound() {
  usePageTitle('Page not found')
  return (
    <EmptyState title="Page not found" description="This page doesn't exist." action={<a href={hrefFor()}>Go to the start page</a>} />
  )
}

function sitesSummary(count: number, allSites: boolean): string {
  const sites = count === 1 ? '1 site' : `${count} sites`
  return allSites ? sites : `${sites} you work on`
}

function siteSummary(isPublic: boolean): string {
  return isPublic ? 'Anyone may read what is published' : 'Read only with a key'
}

export function Shell() {
  const { user } = useSession()
  const shown = useMemo(() => modulesFor(modules, user), [user])
  const rows = useMemo(() => navRows(shown), [shown])
  const route = useRoute()
  const { segments } = route
  const phone = useMediaQuery('(max-width: 760px)')
  const published = useCurrentPageTitle()
  const [menuOpen, setMenuOpen] = useState(false)
  // Set when a rail tile was followed in the drawer: the address changes, but the drawer stays open.
  const [keepMenu, setKeepMenu] = useState(false)
  const [changingPassword, setChangingPassword] = useState(false)
  const mainRef = useRef<HTMLElement>(null)
  const firstRender = useRef(true)
  const match = moduleFor(shown, segments)
  const routeKey = segments.join('/') + '?' + route.query.toString()
  const homeHref = hrefFor()
  const pageTitle = published && published.area === (segments[0] ?? '') ? published.title : null

  // Following a link in the drawer closes it.
  const [shownRoute, setShownRoute] = useState(routeKey)
  if (shownRoute !== routeKey) {
    setShownRoute(routeKey)
    if (keepMenu) setKeepMenu(false)
    else setMenuOpen(false)
  }

  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false
      return
    }
    // A change of the address within a page (a query used up) leaves focus where it is: the control that
    // changed it is still there.
    const main = mainRef.current
    if (!main) return
    const active = document.activeElement
    if (active && active !== main && main.contains(active)) return
    return focusHeading(main)
  }, [routeKey])

  // The rail's sites: the same list the sites' pages load, so a change shows in both at once.
  const sitesQuery = useQuery({ queryKey: sitesKey, queryFn: listSites })
  const sites = useMemo(() => sitesQuery.data ?? [], [sitesQuery.data])
  const tile = selectTile(route, sites.map((site) => site.key))
  const site = tile === ALL ? null : (sites.find((candidate) => candidate.key === tile) ?? null)
  // The selected site's content types, for its rows: the same list its pages load.
  const typesQuery = useQuery({ queryKey: typesKey(site?.key ?? ''), queryFn: () => listTypes(site?.key ?? ''), enabled: site !== null })
  const columnRows = site ? siteRows(site.key, user.role === 'admin', site ? (typesQuery.data ?? []) : []) : rows
  const sidebar: SidebarProps = {
    homeHref,
    tile,
    sites,
    column: {
      title: site ? site.name : 'All sites',
      summary: site ? siteSummary(site.public) : sitesSummary(sites.length, user.all_sites),
      rows: columnRows,
      currentRow: currentRow(columnRows, route),
    },
    onChangePassword: () => setChangingPassword(true),
    // In the drawer, following a tile shows its column: the drawer stays open.
    onTile: () => setKeepMenu(true),
  }

  const content =
    segments.length === 0 ? (
      <PageFrame key="start">
        <StartPage />
      </PageFrame>
    ) : match ? (
      <ModulePage key={match.module.id} module={match.module} segments={match.rest} />
    ) : (
      <NotFound />
    )

  return (
    <div className="shell" data-layout={phone ? 'phone' : 'wide'}>
      {phone ? (
        <header className="topbar">
          <Drawer side="left" open={menuOpen} onOpenChange={setMenuOpen}>
            <DrawerTrigger className="topbar-menu" aria-label="Open navigation">
              <MenuIcon />
            </DrawerTrigger>
            <DrawerBackdrop className="nav-drawer-backdrop" />
            <DrawerContent className="nav-drawer">
              <DrawerTitle className="visually-hidden">Navigation</DrawerTitle>
              <Sidebar {...sidebar} inDrawer />
            </DrawerContent>
          </Drawer>
          <Brand href={homeHref} />
          {pageTitle ? <span className="topbar-context">{pageTitle}</span> : null}
        </header>
      ) : (
        <div className="shell-side">
          <Sidebar {...sidebar} />
        </div>
      )}
      <main className="shell-main" ref={mainRef} tabIndex={-1} aria-label={pageTitle ?? undefined}>
        <div className="shell-content">
          {user.role === 'admin' && user.all_sites ? <UpdateNotice onUpdatesPage={segments[0] === 'updates'} /> : null}
          {content}
        </div>
      </main>
      <ChangePasswordDialog open={changingPassword} onOpenChange={setChangingPassword} />
    </div>
  )
}
