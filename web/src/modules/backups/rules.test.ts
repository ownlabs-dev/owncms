import { describe, expect, it } from 'vitest'
import {
  draftOf,
  emptyDraft,
  lastRunText,
  newPlaceOf,
  parseTimes,
  retentionText,
  runSummary,
  scheduleText,
  secretsOf,
  sizeText,
  validateConnection,
  validateSchedule,
  whereText,
} from './rules.ts'
import type { BackupRun, Place } from './types.ts'

const fmt = { locale: 'en-US', timeZone: 'UTC' }

const run = (over: Partial<BackupRun> = {}): BackupRun => ({
  id: 'r1',
  trigger: 'manual',
  status: 'succeeded',
  started_at: '2026-12-07T03:00:00Z',
  finished_at: '2026-12-07T03:01:00Z',
  snapshot_id: 's1',
  files: 12,
  bytes: 3 * 1024 * 1024,
  new_bytes: 2048,
  uploaded: 4096,
  pruned: 0,
  error: '',
  skipped: 0,
  skipped_first: [],
  parts: [],
  ...over,
})

const place = (over: Partial<Place> = {}): Place => ({
  id: 'p1',
  name: 'Disk',
  description: 'the folder /srv/backups',
  settings: { kind: 'local', dir: '/srv/backups' },
  secrets_set: [],
  repository_id: 'x',
  schedule: { times: ['03:00'] },
  retention: { last: 0, daily: 7, weekly: 4, monthly: 6 },
  next_run: null,
  last_run: null,
  last_success: null,
  running: null,
  requested: false,
  created_by: 'ada@example.com',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
  ...over,
})

describe('words', () => {
  it('names the place', () => {
    expect(whereText({ kind: 'local', dir: '/srv/backups' })).toBe('/srv/backups')
    expect(whereText({ kind: 's3', bucket: 'b', prefix: 'cms', endpoint: 'https://s3.example.com' })).toBe('Bucket b/cms at https://s3.example.com')
    expect(whereText({ kind: 'sftp', user: 'u1', addr: 'box:23' })).toBe('u1@box:23 in the home folder')
  })

  it('says sizes, schedules and what is kept', () => {
    expect(sizeText(500)).toBe('500 bytes')
    expect(sizeText(3 * 1024 * 1024)).toBe('3.0 MB')
    expect(sizeText(5 * 1024 ** 3)).toBe('5.0 GB')
    expect(scheduleText([])).toBe('Only when you start one')
    expect(scheduleText(['03:00'])).toBe('Every day at 03:00 (server time)')
    expect(scheduleText(['03:00', '12:00', '18:00'])).toBe('Every day at 03:00, 12:00 and 18:00 (server time)')
    // The next backup on the server's clock, whatever the browser's time zone.
    for (const timeZone of ['UTC', 'Pacific/Auckland', 'America/Los_Angeles']) {
      expect(scheduleText(['03:00'], '2026-12-08T03:00:00+01:00', { locale: 'en-US', timeZone })).toBe(
        'Every day at 03:00 (server time), next on Dec 8, 2026 at 03:00',
      )
    }
    expect(retentionText({ last: 0, daily: 7, weekly: 4, monthly: 6 })).toBe(
      'Keeps one a day for 7 days, one a week for 4 weeks and one a month for 6 months',
    )
    expect(retentionText({ last: 1, daily: 0, weekly: 0, monthly: 0 })).toBe('Keeps the newest 1')
  })

  it('tells how the last backup went', () => {
    expect(lastRunText(place(), fmt)).toEqual({ tone: 'neutral', text: 'No backup yet' })
    expect(lastRunText(place({ last_run: run() }), fmt)).toEqual({ tone: 'positive', text: 'Backed up on Dec 7, 2026, 3:01 AM, 3.0 MB' })
    expect(lastRunText(place({ last_run: run({ status: 'failed' }) }), fmt).tone).toBe('warning')
    expect(lastRunText(place({ requested: true }), fmt).text).toBe('Starts when the backup under way is done')
    const running = { trigger: 'manual', started_at: '', progress: { part: 'media', files: 3, bytes: 0, new_bytes: 0, uploaded: 0, updated_at: '' } }
    expect(lastRunText(place({ running }), fmt).text).toBe('Backing up now (images and files, 3 files so far)')
  })

  it('sums a run up', () => {
    expect(runSummary(run())).toBe('12 files, 3.0 MB; 2 KB new')
    expect(runSummary(run({ pruned: 2, skipped: 1 }))).toBe('12 files, 3.0 MB; 2 KB new; 2 old backups removed; 1 file could not be read and was left out')
    expect(runSummary(run({ status: 'failed', error: 'the place did not answer in time' }))).toBe('the place did not answer in time')
  })
})

describe('the form', () => {
  it('reads daily times', () => {
    expect(parseTimes('15:30, 3:00 03:00')).toEqual({ times: ['03:00', '15:30'] })
    expect(parseTimes('')).toEqual({ times: [] })
    expect(parseTimes('24:00')).toEqual({ error: '"24:00" is not a time like 03:00.' })
  })

  it('checks the connection by kind', () => {
    expect(validateConnection({ ...emptyDraft, kind: 'local', dir: 'backups' }).dir).toMatch(/full path/)
    const s3 = validateConnection({ ...emptyDraft, name: 'x', kind: 's3' })
    expect(Object.keys(s3).sort()).toEqual(['accessKeyId', 'bucket', 'region', 'secretAccessKey'])
    expect(validateConnection({ ...emptyDraft, name: 'x', kind: 's3', region: 'r', bucket: 'b', accessKeyId: 'a' }, ['secret_access_key'])).toEqual({})
    const sftp = validateConnection({ ...emptyDraft, name: 'x', kind: 'sftp', addr: 'h', user: 'u' })
    expect(Object.keys(sftp).sort()).toEqual(['hostKeys', 'password'])
  })

  it('checks the schedule and what is kept', () => {
    expect(validateSchedule(emptyDraft)).toEqual({})
    expect(validateSchedule({ ...emptyDraft, keepDaily: '0', keepWeekly: '0', keepMonthly: '0' }).keepDaily).toBe('Keep at least one backup.')
    expect(validateSchedule({ ...emptyDraft, keepWeekly: '-1' }).keepWeekly).toBe('Enter a number from 0.')
    expect(validateSchedule({ ...emptyDraft, times: 'noon' }).times).toMatch(/not a time/)
  })

  it('sends only what the kind uses and the secrets typed in', () => {
    const d = { ...emptyDraft, name: ' Disk ', kind: 'local' as const, dir: '/srv/b ', secretAccessKey: 'x', times: '4:00' }
    expect(newPlaceOf(d)).toEqual({
      name: 'Disk',
      settings: { kind: 'local', dir: '/srv/b' },
      secrets: {},
      schedule: { times: ['04:00'] },
      retention: { last: 0, daily: 7, weekly: 4, monthly: 6 },
    })
    expect(secretsOf({ ...emptyDraft, kind: 'sftp', privateKey: 'KEY ' })).toEqual({ private_key: 'KEY\n' })
    expect(draftOf(place({ schedule: { times: ['01:00', '13:00'] } })).times).toBe('01:00, 13:00')
  })
})
