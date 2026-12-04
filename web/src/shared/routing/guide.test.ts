import { describe, expect, it } from 'vitest'
import { guideHref } from './guide.ts'

describe('guideHref', () => {
  it('links to a page of the wiki', () => {
    expect(guideHref('AI-programs')).toBe('https://github.com/ownlabs-dev/owncms/wiki/AI-programs')
    expect(guideHref('Reference', 'the-data-directory')).toBe(
      'https://github.com/ownlabs-dev/owncms/wiki/Reference#the-data-directory',
    )
  })
})
