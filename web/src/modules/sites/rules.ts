import { hrefFor } from '../../shared/routing/index.ts'

// The same rules as the server (internal/control/sites.go), so the form says what is wrong before saving.

export const SITES = 'sites'

export function siteHref(key: string, ...rest: string[]): string {
  return hrefFor(SITES, key, ...rest)
}

// The site a page belongs to: #/sites/<key> and everything below it.
export function siteKeyFromSegments(segments: string[]): string | null {
  if (segments[0] !== SITES) return null
  return segments[1]?.trim().toLowerCase() || null
}

const KEY_RE = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/
const LANGUAGE_RE = /^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8}){0,3}$/

const REPLACE: Record<string, string> = {
  ä: 'ae', ö: 'oe', ü: 'ue', ß: 'ss', à: 'a', á: 'a', â: 'a', è: 'e', é: 'e', ê: 'e', ì: 'i', í: 'i', î: 'i',
  ò: 'o', ó: 'o', ô: 'o', ù: 'u', ú: 'u', û: 'u', ç: 'c', ñ: 'n',
}

// A short name for addresses made from the site's name, as the server makes it: "Mein Blög!" → "mein-bloeg".
export function keyFromName(name: string): string {
  let out = ''
  let hyphen = false
  for (const char of name.toLowerCase()) {
    const plain = REPLACE[char] ?? char
    for (const c of plain) {
      if ((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
        out += c
        hyphen = false
      } else if (!hyphen && out.length > 0) {
        out += '-'
        hyphen = true
      }
    }
  }
  let key = out.replace(/^-+|-+$/g, '')
  if (key.length > 63) key = key.slice(0, 63).replace(/-+$/, '')
  return key || 'site'
}

export function keyProblem(key: string): string | null {
  const value = key.trim().toLowerCase()
  if (!value) return 'Enter a short name for the addresses.'
  if (!KEY_RE.test(value)) {
    return 'Use up to 63 lowercase letters, digits and hyphens, not starting or ending with a hyphen.'
  }
  return null
}

export function nameProblem(name: string): string | null {
  const value = name.trim()
  if (!value) return 'Enter a name for the site.'
  if ([...value].length > 100) return 'The name can have at most 100 characters.'
  return null
}

// A language code written the usual way: "de_ch" → "de-CH", "zh-hant-tw" → "zh-Hant-TW"; null if it isn't one.
export function normalizeLanguage(value: string): string | null {
  const tag = value.trim().replace(/_/g, '-')
  if (!LANGUAGE_RE.test(tag)) return null
  return tag
    .split('-')
    .map((part, index) => {
      if (index === 0) return part.toLowerCase()
      if (/^[a-zA-Z]{2}$/.test(part)) return part.toUpperCase()
      if (/^[a-zA-Z]{4}$/.test(part)) return part[0].toUpperCase() + part.slice(1).toLowerCase()
      return part.toLowerCase()
    })
    .join('-')
}

// The name of a language in English, like the rest of the interface ("de-CH" → "Swiss High German"), or the
// code itself.
export function languageName(tag: string, locale = 'en'): string {
  try {
    const names = new Intl.DisplayNames([locale], { type: 'language' })
    const name = names.of(tag)
    return name && name !== tag ? name : tag
  } catch {
    return tag
  }
}

// Adds a language to the list; the result, or a problem to show.
export function addLanguage(languages: string[], value: string): { languages: string[] } | { problem: string } {
  const tag = normalizeLanguage(value)
  if (!tag) return { problem: 'Enter a language code such as en, de or de-CH.' }
  if (languages.includes(tag)) return { problem: `${languageName(tag)} is in the list already.` }
  if (languages.length >= 50) return { problem: 'A site can have at most 50 languages.' }
  return { languages: [...languages, tag] }
}

// Removes a language; the default language moves to the first one left.
export function removeLanguage(languages: string[], defaultLanguage: string, tag: string) {
  const rest = languages.filter((language) => language !== tag)
  return { languages: rest, defaultLanguage: defaultLanguage === tag ? (rest[0] ?? '') : defaultLanguage }
}

// Two letters for a site's tile: "Company blog" → "CB", "Shop" → "Sh".
export function siteInitials(name: string): string {
  const words = name.trim().split(/[\s._-]+/).filter((word) => /[\p{L}\p{N}]/u.test(word))
  if (words.length >= 2) return (firstLetter(words[0]) + firstLetter(words[1])).toUpperCase()
  const letters = [...(words[0] ?? '')].filter((char) => /[\p{L}\p{N}]/u.test(char))
  if (letters.length === 0) return '?'
  return letters[0].toUpperCase() + (letters[1] ?? '').toLowerCase()
}

function firstLetter(word: string): string {
  return [...word].find((char) => /[\p{L}\p{N}]/u.test(char)) ?? ''
}

// One of six tile colours, always the same for a site (by its id, so renaming keeps the colour).
export function siteHue(id: string): number {
  let hash = 0
  for (const char of id) hash = (hash * 31 + char.charCodeAt(0)) >>> 0
  return hash % 6
}

// Where websites read a site's content.
export function contentAddress(origin: string, siteKey: string): string {
  return `${origin.replace(/\/+$/, '')}/content/${siteKey}`
}

// The overview of a site's published content for AI programs.
export function overviewAddress(origin: string, siteKey: string): string {
  return `${contentAddress(origin, siteKey)}/llms.txt`
}

export function keyKindLabel(kind: string): string {
  if (kind === 'read') return 'Reads what is published'
  if (kind === 'preview') return 'Also reads drafts, for previews'
  return kind
}

export function keyNameProblem(name: string): string | null {
  const value = name.trim()
  if (!value) return 'Enter the name of the website that uses the key.'
  if ([...value].length > 100) return 'The name can have at most 100 characters.'
  return null
}
