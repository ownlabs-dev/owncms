import { formatDateTime, type DateFormatOptions } from '../../../shared/format/index.ts'
import type { Delivery, WebhookEvent } from './types.ts'

// The events in the order they are offered, with what they mean for the person.
export const EVENTS: { event: WebhookEvent; label: string; description: string }[] = [
  { event: 'entry.publish', label: 'Published', description: 'An entry is published, also again after a change.' },
  { event: 'entry.unpublish', label: 'Unpublished', description: 'An entry is taken off the website.' },
  { event: 'entry.archive', label: 'Archived', description: 'An entry is put away; it is no longer published.' },
  { event: 'entry.delete', label: 'Deleted', description: 'An entry goes to the bin.' },
  { event: 'entry.restore', label: 'Restored', description: 'An entry comes back from the bin.' },
]

// The events a new webhook starts with: what a website that is built from the content needs.
export const DEFAULT_EVENTS: WebhookEvent[] = ['entry.publish', 'entry.unpublish', 'entry.archive', 'entry.delete', 'entry.restore']

export function eventLabel(event: string): string {
  if (event === 'test') return 'Test'
  return EVENTS.find((e) => e.event === event)?.label ?? event
}

export function nameProblem(name: string): string | null {
  const trimmed = name.trim()
  if (!trimmed) return 'Enter a name, such as Rebuild the website.'
  if ([...trimmed].length > 100) return 'Use at most 100 characters.'
  return null
}

export function addressProblem(address: string): string | null {
  const trimmed = address.trim()
  if (!trimmed) return 'Enter the address to call.'
  let url: URL
  try {
    url = new URL(trimmed)
  } catch {
    return 'Enter a complete address, such as https://example.com/rebuild.'
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') return 'Enter an address that starts with https://.'
  if (url.username || url.password) return "The address can't contain a user name or password."
  return null
}

// The host an address calls, for lists.
export function addressHost(address: string): string {
  try {
    return new URL(address).host
  } catch {
    return address
  }
}

export function durationText(ms: number): string {
  if (ms < 1000) return `${ms} ms`
  return `${(ms / 1000).toFixed(1)} s`
}

// How a delivery went, in a few words, and the tone of its badge.
export function deliveryOutcome(d: Delivery, options?: DateFormatOptions): { tone: 'positive' | 'neutral' | 'warning'; text: string } {
  if (d.state === 'delivered') return { tone: 'positive', text: `Delivered${d.status_code ? ` · ${d.status_code}` : ''}` }
  // The server stops a delivery that waited for its next try when it is sent again by hand.
  if (d.state === 'failed' && d.error.startsWith('sent again by hand')) return { tone: 'neutral', text: 'Replaced by sending it again' }
  if (d.state === 'failed') return { tone: 'warning', text: `Failed${d.status_code ? ` · ${d.status_code}` : ''}` }
  if (d.attempts === 0) return { tone: 'neutral', text: 'Waiting to be sent' }
  const next = d.next_attempt_at ? ` · tried again ${formatDateTime(d.next_attempt_at, options)}` : ''
  return { tone: 'warning', text: `Not delivered yet${next}` }
}

// What went wrong, for a person: the server's sentence with a capital letter.
export function problemText(d: Delivery): string {
  if (!d.error) return ''
  return d.error[0].toUpperCase() + d.error.slice(1) + '.'
}

// Which entries a webhook hears about.
export function typesText(types: string[], names: Map<string, string>): string {
  if (types.length === 0) return 'Entries of every content type'
  return `Entries of ${types.map((key) => names.get(key) ?? key).join(', ')}`
}

// Names OwnCMS sets itself (reservedHeader in internal/control/webhooks.go).
const RESERVED_HEADERS = new Set([
  'host',
  'content-type',
  'content-length',
  'content-encoding',
  'transfer-encoding',
  'connection',
  'keep-alive',
  'upgrade',
  'te',
  'trailer',
  'expect',
  'user-agent',
])
export const MAX_HEADERS = 10

// A header row of the form. savedName: the name it was saved with; while it keeps that name, the
// value on the server (never shown) stays unless a new one is entered.
export type HeaderRow = { key: number; name: string; value: string; savedName: string | null }

export function keepsSavedValue(row: HeaderRow): boolean {
  return row.savedName !== null && row.savedName.toLowerCase() === row.name.trim().toLowerCase()
}

export function headerProblem(row: HeaderRow, rows: HeaderRow[]): string | null {
  const name = row.name.trim()
  if (!name) return 'Enter the name, such as Authorization.'
  if (!/^[A-Za-z0-9!#$%&'*+\-.^_`|~]+$/.test(name)) return 'Use letters, digits and hyphens, such as X-Api-Key.'
  const lower = name.toLowerCase()
  if (RESERVED_HEADERS.has(lower) || lower.startsWith('x-owncms-') || lower.startsWith('proxy-')) return 'OwnCMS sets this one itself; choose another name.'
  const first = rows.find((r) => r.name.trim().toLowerCase() === lower)
  if (first && first.key !== row.key) return 'This name is there twice.'
  if (!row.value.trim() && !keepsSavedValue(row)) return 'Enter the value.'
  if (/[\r\n]/.test(row.value)) return 'The value cannot have line breaks.'
  return null
}
