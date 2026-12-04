import type { User } from '../../shared/session/index.ts'
import type { Access, SiteChoice } from './api.ts'

export const ROLE_NAME = { admin: 'Administrator', editor: 'Editor' } as const

// What the role lets someone do, in the words of the people choosing it.
export const ROLE_TEXT = {
  admin: 'Changes the settings of their sites, and writes and publishes content. Of all sites, they also add sites and people.',
  editor: 'Writes and publishes content on their sites. Changes no settings.',
} as const

function listText(values: string[]): string {
  if (values.length <= 1) return values.join('')
  return `${values.slice(0, -1).join(', ')} and ${values[values.length - 1]}`
}

// The sites of a person by name, in the order of the list; sites deleted meanwhile are left out.
export function siteNames(ids: string[], sites: SiteChoice[]): string[] {
  return sites.filter((site) => ids.includes(site.id)).map((site) => site.name)
}

// What the row of a person says about them: "Administrator of all sites", "Editor of Blog and Shop".
export function accessText(person: Pick<User, 'role' | 'all_sites' | 'sites'>, sites: SiteChoice[]): string {
  const role = ROLE_NAME[person.role]
  if (person.all_sites) return `${role} of all sites`
  const names = siteNames(person.sites, sites)
  if (names.length === 0) return `${role}, no site at the moment`
  return `${role} of ${listText(names)}`
}

// What is wrong with the choice, or null.
export function accessProblem(access: Access): string | null {
  if (!access.all_sites && access.sites.length === 0) return 'Choose at least one site, or let them work on all sites.'
  return null
}

export function toggleSite(sites: string[], id: string, on: boolean): string[] {
  const rest = sites.filter((site) => site !== id)
  return on ? [...rest, id] : rest
}

// A password to pass on: 16 characters without letters that are easily confused, read out or typed once. The
// person chooses their own at the first sign-in.
const ALPHABET = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'

export function makePassword(
  random: (bytes: Uint8Array<ArrayBuffer>) => Uint8Array = (bytes) => crypto.getRandomValues(bytes),
): string {
  const out: string[] = []
  // Rejection sampling keeps every character equally likely.
  const limit = 256 - (256 % ALPHABET.length)
  while (out.length < 16) {
    for (const byte of random(new Uint8Array(32))) {
      if (byte < limit && out.length < 16) out.push(ALPHABET[byte % ALPHABET.length])
    }
  }
  // Groups of four are easier to read out.
  return [0, 4, 8, 12].map((at) => out.slice(at, at + 4).join('')).join('-')
}
