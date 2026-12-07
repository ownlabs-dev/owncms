import { describe, expect, it } from 'vitest'
import { addressHost, addressProblem, deliveryOutcome, durationText, eventLabel, headerProblem, nameProblem, problemText, typesText, type HeaderRow } from './rules.ts'
import type { Delivery } from './types.ts'

const base: Delivery = {
  id: 'd1',
  event_id: 'e1',
  event: 'entry.publish',
  state: 'delivered',
  attempts: 1,
  created_at: '2026-12-07T10:00:00Z',
  last_attempt_at: '2026-12-07T10:00:00Z',
  next_attempt_at: null,
  status_code: 200,
  response: '',
  duration_ms: 120,
  error: '',
}

describe('webhook rules', () => {
  it('checks names and addresses', () => {
    expect(nameProblem(' ')).toMatch(/Enter a name/)
    expect(nameProblem('Rebuild')).toBeNull()
    expect(addressProblem('')).toMatch(/Enter the address/)
    expect(addressProblem('example.com/hook')).toMatch(/complete address/)
    expect(addressProblem('ftp://example.com')).toMatch(/https/)
    expect(addressProblem('https://a:b@example.com')).toMatch(/user name/)
    expect(addressProblem('https://example.com/hook')).toBeNull()
    expect(addressHost('https://api.example.com:8443/x?y')).toBe('api.example.com:8443')
  })

  it('names events and durations', () => {
    expect(eventLabel('entry.publish')).toBe('Published')
    expect(eventLabel('test')).toBe('Test')
    expect(durationText(87)).toBe('87 ms')
    expect(durationText(2345)).toBe('2.3 s')
  })

  it('says how a delivery went', () => {
    expect(deliveryOutcome(base)).toEqual({ tone: 'positive', text: 'Delivered · 200' })
    expect(deliveryOutcome({ ...base, state: 'failed', status_code: 500 })).toEqual({ tone: 'warning', text: 'Failed · 500' })
    expect(deliveryOutcome({ ...base, state: 'failed', error: 'sent again by hand as a new delivery' }).text).toBe('Replaced by sending it again')
    expect(deliveryOutcome({ ...base, state: 'pending', attempts: 0 })).toEqual({ tone: 'neutral', text: 'Waiting to be sent' })
    const retry = deliveryOutcome({ ...base, state: 'pending', status_code: 0, next_attempt_at: '2026-12-07T10:05:00Z' }, { locale: 'en-GB', timeZone: 'UTC' })
    expect(retry.text).toMatch(/^Not delivered yet · tried again .*10:05/)
    expect(problemText({ ...base, error: 'the receiver answered 500' })).toBe('The receiver answered 500.')
    expect(problemText(base)).toBe('')
  })

  it('names the content types', () => {
    const names = new Map([['post', 'Posts']])
    expect(typesText([], names)).toBe('Entries of every content type')
    expect(typesText(['post', 'page'], names)).toBe('Entries of Posts, page')
  })
})

describe('extra headers', () => {
  const row = (key: number, name: string, value = '', savedName: string | null = null): HeaderRow => ({ key, name, value, savedName })

  it('wants a usable name and a value', () => {
    expect(headerProblem(row(1, 'Authorization', 'Bearer x'), [])).toBeNull()
    expect(headerProblem(row(1, ''), [])).toMatch(/name/)
    expect(headerProblem(row(1, 'Bad Name', 'x'), [])).toMatch(/letters/)
    expect(headerProblem(row(1, 'Content-Type', 'x'), [])).toMatch(/itself/)
    expect(headerProblem(row(1, 'X-Owncms-Event', 'x'), [])).toMatch(/itself/)
    expect(headerProblem(row(1, 'X-Key'), [])).toMatch(/value/)
    expect(headerProblem(row(1, 'X-Key', 'a\nb'), [])).toMatch(/line breaks/)
  })

  it('keeps a saved value while the name stays', () => {
    expect(headerProblem(row(1, 'authorization', '', 'Authorization'), [])).toBeNull()
    expect(headerProblem(row(1, 'X-Other', '', 'Authorization'), [])).toMatch(/value/)
  })

  it('refuses a name twice', () => {
    const rows = [row(1, 'X-Key', 'a'), row(2, 'x-key', 'b')]
    expect(headerProblem(rows[0], rows)).toBeNull()
    expect(headerProblem(rows[1], rows)).toMatch(/twice/)
  })
})
