import { describe, expect, it } from 'vitest'
import { activityLink, splitAtTarget } from './links.ts'

describe('activityLink', () => {
  it('links what still exists', () => {
    expect(activityLink({ target: 'Claude', target_kind: 'token' })).toBe('#/tokens')
    expect(activityLink({ target: 'eli@example.com', target_kind: 'user' })).toBe('#/people')
    expect(activityLink({ target: 'Shop', target_kind: 'site' })).toBe('#/sites')
    expect(activityLink({ target: 'Bucket', target_kind: 'storage' })).toBe('#/storage')
  })

  it('links nothing that is gone, has no page or names nothing', () => {
    // The server leaves the kind out once the token, person, site or storage is gone.
    expect(activityLink({ target: 'Claude' })).toBeNull()
    expect(activityLink({ target: 'eli@example.com' })).toBeNull()
    expect(activityLink({ target: 'Shop' })).toBeNull()
    expect(activityLink({ target: 'Bucket' })).toBeNull()
    expect(activityLink({ target: '', target_kind: 'token' })).toBeNull()
  })
})

describe('splitAtTarget', () => {
  it('finds the target after the actor', () => {
    expect(splitAtTarget('blog added the access token blog', 'blog', 4)).toEqual(['blog added the access token ', 'blog', ''])
    expect(splitAtTarget('anna made a change', 'blog')).toBeNull()
  })
})
