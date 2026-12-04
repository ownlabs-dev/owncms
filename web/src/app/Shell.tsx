import { Drawer, DrawerBackdrop, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer'
import { useEffect, useMemo, useRef, useState } from 'react'
import { modules } from '../modules/registry.ts'
import { useCurrentPageTitle, useMediaQuery, usePageTitle } from '../shared/hooks/index.ts'
import { hrefFor, useRoute } from '../shared/routing/index.ts'
import { useSession } from '../shared/session/index.ts'
import { EmptyState, MenuIcon } from '../shared/ui/index.ts'
import { Brand } from './Brand.tsx'
import { ChangePasswordDialog } from './ChangePasswordDialog.tsx'
import { lazyPage } from './lazyPage.ts'
import { moduleFor, modulesFor, navRows } from './modules.ts'
import { ModulePage, PageFrame } from './ModulePage.tsx'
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

export function Shell() {
  const { user } = useSession()
  const shown = useMemo(() => modulesFor(modules, user), [user])
  const rows = useMemo(() => navRows(shown), [shown])
  const route = useRoute()
  const { segments } = route
  const phone = useMediaQuery('(max-width: 760px)')
  const published = useCurrentPageTitle()
  const [menuOpen, setMenuOpen] = useState(false)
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
    setMenuOpen(false)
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

  const sidebar: SidebarProps = {
    homeHref,
    rows,
    currentRow: rows.find((row) => row.isCurrent(route))?.key ?? null,
    onChangePassword: () => setChangingPassword(true),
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
        <div className="shell-content">{content}</div>
      </main>
      <ChangePasswordDialog open={changingPassword} onOpenChange={setChangingPassword} />
    </div>
  )
}
