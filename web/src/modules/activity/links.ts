import { hrefFor } from '../../shared/routing/index.ts'
import type { Activity } from './types.ts'

// Where the thing an entry names lives now. The server says what it is (target_kind) only while it
// still exists and you may see it; entries about something deleted, removed or never shown link
// nowhere.
export function activityLink({ target, target_kind }: Pick<Activity, 'target' | 'target_kind'>): string | null {
  if (!target) return null
  switch (target_kind) {
    case 'token':
      return hrefFor('tokens')
    case 'storage':
      return hrefFor('storage')
    // The person by their address: the list of people shows them while they can sign in.
    case 'user':
      return hrefFor('people')
    // The entry names the site by its name, which may have changed since: the list shows where it is now.
    case 'site':
      return hrefFor('sites')
    default:
      return null
  }
}

// The sentence split around where it names the target, so that part can be a link. `from` skips the
// actor at the start, whose name may contain the target's.
export function splitAtTarget(sentence: string, target: string, from = 0): [string, string, string] | null {
  const at = sentence.indexOf(target, from)
  if (!target || at < 0) return null
  return [sentence.slice(0, at), target, sentence.slice(at + target.length)]
}
