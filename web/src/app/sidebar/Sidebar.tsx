import { Menu, MenuContent, MenuItem, MenuItemIcon, MenuSeparator, MenuTrigger } from '@ui-sdk/react/menu'
import {
  NavigationMenu,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuLinkIcon,
  NavigationMenuList,
} from '@ui-sdk/react/navigation-menu'
import { createTooltipController, Tooltip, TooltipContent, TooltipTrigger } from '@ui-sdk/react/tooltip'
import { useEffect, useRef, useState, type ReactElement, type ReactNode } from 'react'
import { siteHref, siteHue, siteInitials, type Site } from '../../modules/sites/index.ts'
import type { NavRow } from '../../modules/types.ts'
import { ADD } from '../../shared/areas/index.ts'
import { hrefFor, hrefWithQuery } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { ChevronDownIcon, KeyIcon, OverviewIcon, PlusIcon, ShieldIcon, SignOutIcon } from '../../shared/ui/index.ts'
import { BrandMark } from '../Brand.tsx'
import { accountInitials, ALL } from './selection.ts'

// The sidebar: a rail of tiles (all sites, adding one, then each site) and a column with the rows of the
// selected tile, as in OwnMail. The account menu sits at the bottom of the column.

export type SidebarProps = {
  homeHref: string
  // The selected tile: ALL or a site's key.
  tile: string
  sites: Site[]
  column: { title: string; summary: string; rows: NavRow[]; currentRow: string | null }
  onChangePassword: () => void
  // A tile was followed: in the drawer, its column opens instead of the drawer closing.
  onTile?: () => void
  // In the phone drawer the top bar already shows the brand, and the rail shows names.
  inDrawer?: boolean
}

type Tip = { title: string; detail?: string }

function TipTrigger({
  tips,
  tip,
  render,
  children,
}: {
  tips: ReturnType<typeof createTooltipController<Tip>>
  tip: Tip
  render: ReactElement
  children: ReactNode
}) {
  return (
    <TooltipTrigger controller={tips} payload={tip} render={render}>
      {children}
    </TooltipTrigger>
  )
}

function TileLabel({ children }: { children: ReactNode }) {
  return (
    <span className="tile-label" aria-hidden="true">
      {children}
    </span>
  )
}

function Rail({ homeHref, tile, sites, onTile, inDrawer = false }: SidebarProps) {
  const [tips] = useState(() => createTooltipController<Tip>())
  const { user } = useSession()
  const scrollRef = useRef<HTMLDivElement>(null)
  // Keep the selected site in view, e.g. after opening its page by its address.
  useEffect(() => {
    scrollRef.current?.querySelector('[data-current]')?.scrollIntoView({ block: 'nearest' })
  }, [tile, sites.length])
  // Sites are added by administrators of all sites.
  const addsSites = user.role === 'admin' && user.all_sites

  return (
    <div className="rail" data-expanded={inDrawer ? '' : undefined}>
      {inDrawer ? null : (
        <a className="rail-brand" href={homeHref} aria-label="OwnCMS, start page">
          <BrandMark />
        </a>
      )}
      <div className="rail-top">
        <NavigationMenu aria-label="Overview" orientation="vertical" className="rail-nav">
          <NavigationMenuList>
            <NavigationMenuItem>
              <TipTrigger
                tips={tips}
                tip={{ title: 'All sites', detail: 'Start page, sites and access tokens' }}
                render={
                  <NavigationMenuLink
                    href={homeHref}
                    current={tile === ALL}
                    aria-label="All sites"
                    className="tile"
                    data-kind="all"
                    onClick={tile === ALL ? undefined : onTile}
                  />
                }
              >
                <span className="tile-face">
                  <OverviewIcon />
                </span>
                <TileLabel>All sites</TileLabel>
              </TipTrigger>
            </NavigationMenuItem>
            {addsSites ? (
              <NavigationMenuItem>
                <TipTrigger
                  tips={tips}
                  tip={{ title: ADD.site }}
                  render={
                    <NavigationMenuLink href={hrefWithQuery(['sites'], { new: '1' })} aria-label={ADD.site} className="tile" data-kind="add" />
                  }
                >
                  <span className="tile-face">
                    <PlusIcon />
                  </span>
                  <TileLabel>{ADD.site}</TileLabel>
                </TipTrigger>
              </NavigationMenuItem>
            ) : null}
          </NavigationMenuList>
        </NavigationMenu>
      </div>

      <div ref={scrollRef} className="rail-scroll">
        {sites.length > 0 ? (
          <NavigationMenu aria-label="Sites" orientation="vertical" className="rail-nav">
            <NavigationMenuList>
              {sites.map((site) => (
                <NavigationMenuItem key={site.id}>
                  <TipTrigger
                    tips={tips}
                    tip={{ title: site.name, detail: site.public ? 'Anyone may read what is published' : 'Read only with a key' }}
                    render={
                      <NavigationMenuLink
                        href={siteHref(site.key)}
                        current={tile === site.key}
                        aria-label={site.name}
                        className="tile"
                        data-kind="site"
                        onClick={tile === site.key ? undefined : onTile}
                      />
                    }
                  >
                    <span className="tile-face" data-hue={siteHue(site.id)}>
                      <span aria-hidden="true">{siteInitials(site.name)}</span>
                    </span>
                    <TileLabel>{site.name}</TileLabel>
                  </TipTrigger>
                </NavigationMenuItem>
              ))}
            </NavigationMenuList>
          </NavigationMenu>
        ) : null}
      </div>

      {/* No tooltips in the drawer: the names show next to the tiles there. */}
      {inDrawer ? null : (
        <Tooltip controller={tips}>
          <TooltipContent<Tip> side="right" sideOffset={10} className="rail-tip">
            {(state) =>
              state.payload ? (
                <>
                  <span className="rail-tip-title">{state.payload.title}</span>
                  {state.payload.detail ? <span className="rail-tip-detail">{state.payload.detail}</span> : null}
                </>
              ) : null
            }
          </TooltipContent>
        </Tooltip>
      )}
    </div>
  )
}

function Column({ column, onChangePassword }: SidebarProps) {
  const { user, signOut } = useSession()
  return (
    <div className="column">
      <header className="column-head">
        <h2 className="column-title">{column.title}</h2>
        <span className="column-summary">{column.summary}</span>
      </header>
      <div className="column-scroll">
        <NavigationMenu aria-label={`Pages of ${column.title}`} orientation="vertical" className="column-nav">
          <NavigationMenuList>
            {column.rows.map((row) => (
              <NavigationMenuItem key={row.key}>
                <NavigationMenuLink href={row.href} current={column.currentRow === row.key} className="nav-row">
                  <NavigationMenuLinkIcon>
                    <row.icon />
                  </NavigationMenuLinkIcon>
                  <span className="nav-row-text">
                    <span className="nav-row-label">{row.label}</span>
                  </span>
                </NavigationMenuLink>
              </NavigationMenuItem>
            ))}
          </NavigationMenuList>
        </NavigationMenu>
      </div>
      <Menu>
        <MenuTrigger className="account" aria-label={`Your account, ${user.email}`}>
          <span className="account-face" aria-hidden="true">
            {accountInitials(user.email)}
          </span>
          <span className="account-text">
            <span className="account-email">{user.email}</span>
            <span className="account-role">
              {user.role === 'admin' ? 'Administrator' : 'Editor'}
              {user.all_sites ? '' : ' of some sites'}
            </span>
          </span>
          <ChevronDownIcon />
        </MenuTrigger>
        <MenuContent side="top" align="start">
          <MenuItem onSelect={onChangePassword}>
            <MenuItemIcon>
              <KeyIcon />
            </MenuItemIcon>
            Change password
          </MenuItem>
          <MenuItem
            onSelect={() => {
              window.location.hash = hrefFor('account', 'two-factor')
            }}
          >
            <MenuItemIcon>
              <ShieldIcon />
            </MenuItemIcon>
            Two-factor sign-in
          </MenuItem>
          <MenuSeparator />
          <MenuItem onSelect={signOut}>
            <MenuItemIcon>
              <SignOutIcon />
            </MenuItemIcon>
            Sign out
          </MenuItem>
        </MenuContent>
      </Menu>
    </div>
  )
}

export function Sidebar(props: SidebarProps) {
  return (
    <div className="sidebar" data-in-drawer={props.inDrawer ? '' : undefined}>
      <Rail {...props} />
      <Column {...props} />
    </div>
  )
}
