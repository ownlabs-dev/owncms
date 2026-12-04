import { describe, expect, it } from 'vitest'
import { activityLink, splitAtTarget } from './links.ts'

describe('activityLink', () => {
  it('links what still exists', () => {
    expect(activityLink({ action: 'token.create', target: 'Claude' })).toBe('#/tokens')
    expect(activityLink({ action: 'user.create', target: 'eli@example.com' })).toBe('#/people')
    expect(activityLink({ action: 'user.access', target: 'eli@example.com' })).toBe('#/people')
    expect(activityLink({ action: 'storage.use', target: 'Bucket' })).toBe('#/storage')
    expect(activityLink({ action: 'storage.delete', target: 'Bucket' })).toBeNull()
  })

  it('links nothing that was removed or has no page', () => {
    expect(activityLink({ action: 'token.delete', target: 'Claude' })).toBeNull()
    expect(activityLink({ action: 'user.delete', target: 'eli@example.com' })).toBeNull()
    expect(activityLink({ action: 'user.password', target: 'anna@example.com' })).toBeNull()
    expect(activityLink({ action: 'token.create', target: '' })).toBeNull()
  })
})

describe('splitAtTarget', () => {
  it('finds the target after the actor', () => {
    expect(splitAtTarget('blog added the access token blog', 'blog', 4)).toEqual(['blog added the access token ', 'blog', ''])
    expect(splitAtTarget('anna made a change', 'blog')).toBeNull()
  })
})
