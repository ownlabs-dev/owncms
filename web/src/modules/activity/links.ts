import { hrefFor } from '../../shared/routing/index.ts'
import type { Activity } from './types.ts'

// Where the thing an entry names lives now, read from the action and its target alone. Entries
// that removed the thing link nowhere.
export function activityLink({ action, target }: Pick<Activity, 'action' | 'target'>): string | null {
  if (!target || /\.delete$/.test(action)) return null
  switch (action) {
    case 'token.create':
      return hrefFor('tokens')
    case 'storage.create':
    case 'storage.update':
    case 'storage.use':
      return hrefFor('storage')
    // The person by their address: the list of people shows them while they can sign in.
    case 'user.create':
    case 'user.access':
    case 'user.password-set':
      return hrefFor('people')
    // The entry names the site by its name, which may have changed since: the list shows where it is now.
    case 'site.create':
    case 'site.update':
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
