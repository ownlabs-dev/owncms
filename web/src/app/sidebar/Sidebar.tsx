import {
  Menu,
  MenuContent,
  MenuItem,
  MenuItemIcon,
  MenuSeparator,
  MenuTrigger,
} from '@ui-sdk/react/menu'
import {
  NavigationMenu,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuLinkIcon,
  NavigationMenuList,
} from '@ui-sdk/react/navigation-menu'
import type { NavRow } from '../../modules/types.ts'
import { useSession } from '../../shared/session/index.ts'
import { ChevronDownIcon, KeyIcon, SignOutIcon } from '../../shared/ui/index.ts'
import { Brand } from '../Brand.tsx'

// The sidebar: the brand, the areas, and the account menu at the bottom. When OwnCMS manages several sites,
// a rail of sites goes in front of this column, and the column shows the rows of the selected site.

export type SidebarProps = {
  homeHref: string
  rows: NavRow[]
  currentRow: string | null
  onChangePassword: () => void
  // In the phone drawer the top bar already shows the brand.
  inDrawer?: boolean
}

function initialsOf(email: string): string {
  const name = email.split('@')[0] ?? ''
  const parts = name.split(/[._-]+/).filter(Boolean)
  const letters = parts.length > 1 ? parts[0][0] + parts[1][0] : name.slice(0, 2)
  return letters.toUpperCase() || '?'
}

export function Sidebar({ homeHref, rows, currentRow, onChangePassword, inDrawer = false }: SidebarProps) {
  const { user, signOut } = useSession()
  return (
    <div className="sidebar" data-in-drawer={inDrawer ? '' : undefined}>
      <div className="column">
        {inDrawer ? null : (
          <header className="column-head">
            <Brand href={homeHref} />
          </header>
        )}
        <div className="column-scroll">
          <NavigationMenu aria-label="Areas" orientation="vertical" className="column-nav">
            <NavigationMenuList>
              {rows.map((row) => (
                <NavigationMenuItem key={row.key}>
                  <NavigationMenuLink href={row.href} current={currentRow === row.key} className="nav-row">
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
              {initialsOf(user.email)}
            </span>
            <span className="account-text">
              <span className="account-email">{user.email}</span>
              <span className="account-role">{user.role === 'admin' ? 'Administrator' : 'Editor'}</span>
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
    </div>
  )
}
