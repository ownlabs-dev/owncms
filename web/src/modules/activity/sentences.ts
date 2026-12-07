import type { Activity } from './types.ts'

export const LIMITS = [50, 100, 200] as const

export function nextLimit(limit: number): number | null {
  return LIMITS.find((candidate) => candidate > limit) ?? null
}

type Entry = Pick<Activity, 'actor' | 'action' | 'target'>

function about(target: string, withTarget: (target: string) => string, without: string): string {
  return target ? withTarget(target) : without
}

// The server names a change made with an access token "<person> via token <name>": say which assistant or
// program it was in words.
const VIA_TOKEN = ' via token '

export function describeActor(actor: string): string {
  if (!actor) return 'Someone'
  if (actor === 'system') return 'OwnCMS'
  const at = actor.indexOf(VIA_TOKEN)
  if (at < 0) return actor
  return `${actor.slice(0, at)} through ${actor.slice(at + VIA_TOKEN.length)}`
}

function capitalize(text: string): string {
  return text ? text[0].toUpperCase() + text.slice(1) : text
}

// The server describes a person's access as "<role> of all sites" or "<role> of <site>, <site>".
export function describeAccess(detail: string): string {
  const match = /^(admin|editor) of (.+)$/.exec(detail)
  if (!match) return capitalize(detail)
  const role = match[1] === 'admin' ? 'Administrator' : 'Editor'
  return `${role} of ${match[2]}`
}

// What kind of file a media type is, in words.
function fileKind(type: string): string {
  if (type === 'image/svg+xml') return 'Drawing'
  if (type.startsWith('image/')) return `${type.slice(6).toUpperCase()} image`
  if (type === 'application/pdf') return 'PDF document'
  if (type.startsWith('video/')) return 'Video'
  if (type.startsWith('audio/')) return 'Audio'
  if (type.startsWith('text/')) return 'Text'
  return 'File'
}

// Where a place keeps files, as the server writes it: "S3 bucket media/site at https://…" or
// "SFTP user@host in folder".
function describeStorage(detail: string): string {
  if (detail.startsWith('S3 bucket ')) return `Object storage: bucket ${detail.slice('S3 bucket '.length)}`
  if (detail.startsWith('SFTP ')) return `Server over SFTP: ${detail.slice('SFTP '.length)}`
  return capitalize(detail)
}

// The events a webhook sends, as the server names them ("entry.publish"), in words.
const WEBHOOK_EVENTS: Record<string, string> = {
  'entry.publish': 'published',
  'entry.unpublish': 'unpublished',
  'entry.archive': 'archived',
  'entry.delete': 'deleted',
  'entry.restore': 'restored',
  test: 'test event',
}

function webhookEvents(list: string): string {
  return list
    .split(', ')
    .map((e) => WEBHOOK_EVENTS[e] ?? e)
    .join(', ')
}

// What the server writes about a webhook: "<host>; <events>" when it is added, "address <host>; events <events>;
// turned on|off" for a change, both with "headers <names>" or "no headers" when the extra headers changed (never
// their values), the host when it is deleted, the event when one is sent again.
function describeWebhook(action: string, detail: string): string {
  if (action === 'webhook.redeliver') return capitalize(webhookEvents(detail))
  if (action === 'webhook.delete') return `Called ${detail}`
  return detail
    .split('; ')
    .map((part, i) => {
      if (part.startsWith('headers ')) return `Sends the headers ${part.slice(8)}`
      if (part === 'no headers') return 'Sends no extra headers'
      if (action === 'webhook.create' && i === 0) return `Calls ${part}`
      if (action === 'webhook.create') return `When entries are ${webhookEvents(part)}`
      if (part.startsWith('address ')) return `Now calls ${part.slice(8)}`
      if (part.startsWith('events ')) return `When entries are ${webhookEvents(part.slice(7))}`
      return capitalize(part)
    })
    .join(' · ')
}

// What the server writes about a backup run: "backup <id> (scheduled|asked for): 12 files, 3.0 MiB; 1.2 MiB
// new, 900 KiB uploaded; …" or "backup failed (…): <reason>".
function describeBackupRun(detail: string): string {
  const failed = /^backup failed \((scheduled|asked for)\): (.*)$/.exec(detail)
  if (failed) return `${failed[1] === 'scheduled' ? 'On schedule' : 'Started by hand'} · Failed: ${failed[2]}`
  const done = /^backup \S+ \((scheduled|asked for)\): (.*)$/.exec(detail)
  if (!done) return capitalize(detail)
  const [size, ...rest] = done[2].split('; ')
  const parts = [done[1] === 'scheduled' ? 'On schedule' : 'Started by hand', size]
  for (const part of rest) {
    if (part.endsWith(' uploaded')) continue
    parts.push(part)
  }
  return parts.join(' · ')
}

// Where a place for backups is, as the server writes it.
function describeBackupPlace(detail: string): string {
  return detail
    .split('; ')
    .map((part) => {
      if (part.startsWith('the folder ')) return `Folder ${part.slice('the folder '.length)} on this server`
      if (part.startsWith('the recovery key was shown')) return 'The recovery key was shown and waits to be confirmed as kept safe'
      return describeStorage(part)
    })
    .join(' · ')
    .replace(', with the backups already there', ', with the backups already there')
}

// How OwnCMS updates, as the server writes it ("updates with the update container" and so on), in words.
function describeUpdateSetting(change: string): string {
  switch (change) {
    case 'looks for new versions':
      return 'Looks for new versions'
    case 'does not look for new versions':
      return 'No longer looks for new versions'
    case 'updates with the update container':
      return 'Updates on this server by itself'
    case 'updates with the deploy hook':
      return 'Updates through the hosting platform'
    case 'updates by hand':
      return 'Updated by hand'
    case 'deploy hook removed':
      return 'Address of the hosting platform removed'
    case 'deploy hook token changed':
      return 'New token for the hosting platform'
    case 'deploy hook token removed':
      return 'Token for the hosting platform removed'
  }
  if (change.startsWith('deploy hook ')) return `Calls ${change.slice('deploy hook '.length)}`
  return capitalize(change)
}

export function describeDetail({ action, detail }: Pick<Activity, 'action' | 'detail'>): string {
  if (!detail) return ''
  switch (action) {
    case 'setup':
      return ''
    case 'user.password-reset':
    case 'user.password-set':
      return detail
        .split('; ')
        .map((part) => {
          if (part === 'on the command line') return 'On the server itself'
          if (part === 'two-factor sign-in turned off') return 'The code from an app is no longer asked for'
          return capitalize(part)
        })
        .join(' · ')
    case 'token.create':
      return detail
        .replace(/^read access/, 'Read only')
        .replace(/^write access/, 'Read and change')
        .replace(', ', ' · ')
        .replace(/expires after (\d+) days/, 'Stops working after $1 days')
        .replace('never expires', 'Never expires')
    case 'site.create':
      return detail.replace(/^key ([^,]+), languages /, 'Short name $1 · ')
    case 'site.update':
      return detail
        .split('; ')
        .map((change) => {
          if (change.startsWith('name ')) return `Renamed to ${change.slice(5)}`
          if (change.startsWith('key ')) return `Short name now ${change.slice(4)}`
          if (change.startsWith('languages ')) return capitalize(change.replace(' (default ', ', written first in ').replace(/\)$/, ''))
          if (change === 'published content public') return 'Anyone may read what is published'
          if (change === 'published content only with a read key') return 'Published content only with a key'
          if (change === 'all revisions kept') return 'Every earlier version is kept'
          if (/^the newest \d+ revisions kept$/.test(change)) return change.replace(/^the newest (\d+) revisions kept$/, 'The newest $1 versions of each entry are kept')
          return capitalize(change)
        })
        .join(' · ')
    case 'site.delete':
      return ''
    case 'key.create':
    case 'key.delete':
      if (detail === 'read') return 'Reads what is published'
      if (detail === 'preview') return 'Also reads drafts, for previews'
      return capitalize(detail)
    case 'storage.create':
    case 'storage.update':
      return describeStorage(detail)
    case 'webhook.create':
    case 'webhook.update':
    case 'webhook.delete':
    case 'webhook.redeliver':
      return describeWebhook(action, detail)
    case 'backup.target_add':
      return describeBackupPlace(detail)
    case 'backup.target_update':
      return detail
        .split('; ')
        .map((change) => {
          if (change.startsWith('name ')) return `Renamed to ${change.slice(5)}`
          if (change.startsWith('settings: ')) return `New connection: ${describeBackupPlace(change.slice('settings: '.length))}`
          if (change === 'only when asked') return 'Backs up only when asked'
          if (change.startsWith('daily at ')) return `Backs up every day at ${change.slice('daily at '.length)}`
          if (change.startsWith('keep ')) return capitalize(change.replace(/^keep /, 'keeps '))
          return capitalize(change)
        })
        .join(' · ')
    case 'backup.target_remove':
      return 'The backups there were kept'
    case 'backup.run':
      return describeBackupRun(detail)
    case 'backup.recovery_key_shown':
    case 'backup.recovery_key_confirmed':
      return ''
    case 'update.start':
      return detail
        .replace(/^from (\S+) with the update container$/, 'From version $1 · on this server by itself')
        .replace(/^from (\S+) with the deploy hook$/, 'From version $1 · through the hosting platform')
    case 'update.settings':
      return detail.split('; ').map(describeUpdateSetting).join(' · ')
    case 'medium.upload': {
      // "<type>, <size>", such as "image/png, 820 KB".
      const [type, size] = detail.split(', ')
      return size ? `${fileKind(type)} · ${size}` : capitalize(detail)
    }
    case 'type.create':
      return detail.replace(/^key /, 'Short name ')
    case 'type.update':
      return detail
        .split(', ')
        .map((change) => {
          if (change.startsWith('name ')) return `Renamed to ${change.slice(5)}`
          if (change === 'description') return 'New description'
          if (change === 'fields') return 'Fields changed'
          if (/^values removed from \d+ entr/.test(change)) return capitalize(change.replace('values removed from', 'Values removed from'))
          return capitalize(change)
        })
        .join(' · ')
    case 'type.delete':
      return ''
    case 'entry.create':
    case 'entry.create-publish':
    case 'entry.update':
    case 'entry.publish':
    case 'entry.unpublish':
    case 'entry.archive':
    case 'entry.unarchive':
    case 'entry.delete':
    case 'entry.revert':
      // The reason the person or AI program gave.
      return `“${detail}”`
    case 'user.create':
    case 'user.access':
      return describeAccess(detail)
    default:
      return detail
  }
}

export function describeActivity({ actor, action, target }: Entry): string {
  const who = describeActor(actor)
  switch (action) {
    case 'setup':
      return `${who} set up OwnCMS`
    case 'token.create':
      return about(target, (t) => `${who} added the access token ${t}`, `${who} added an access token`)
    case 'token.delete':
      return about(target, (t) => `${who} deleted the access token ${t}`, `${who} deleted an access token`)
    case 'user.password':
      return `${who} changed their password`
    case 'user.password-reset':
      return about(target, (t) => `A new password was set for ${t}`, 'A new password was set')
    case 'user.create':
      return about(target, (t) => `${who} added ${t}`, `${who} added someone`)
    case 'user.access':
      return about(target, (t) => `${who} changed what ${t} may do`, `${who} changed what someone may do`)
    case 'user.password-set':
      return about(target, (t) => `${who} set a new password for ${t}`, `${who} set a new password for someone`)
    case 'user.delete':
      return about(target, (t) => `${who} removed ${t}`, `${who} removed someone`)
    case 'user.two-factor-on':
      return `${who} turned on two-factor sign-in`
    case 'user.two-factor-off':
      return `${who} turned off two-factor sign-in`
    case 'user.backup-codes':
      return `${who} made new backup codes`
    case 'site.create':
      return about(target, (t) => `${who} added the site ${t}`, `${who} added a site`)
    case 'site.update':
      return about(target, (t) => `${who} changed the site ${t}`, `${who} changed a site`)
    case 'site.delete':
      return about(target, (t) => `${who} deleted the site ${t}`, `${who} deleted a site`)
    case 'key.create':
      return about(target, (t) => `${who} made the key for websites ${t}`, `${who} made a key for websites`)
    case 'key.delete':
      return about(target, (t) => `${who} revoked the key for websites ${t}`, `${who} revoked a key for websites`)
    case 'medium.upload':
      return about(target, (t) => `${who} uploaded ${t}`, `${who} uploaded an image or file`)
    case 'medium.update':
      return about(target, (t) => `${who} changed ${t}`, `${who} changed an image or file`)
    case 'medium.delete':
      return about(target, (t) => `${who} deleted ${t}`, `${who} deleted an image or file`)
    case 'storage.create':
      return about(target, (t) => `${who} added the place ${t} for images and files`, `${who} added a place for images and files`)
    case 'storage.update':
      return about(target, (t) => `${who} changed the place ${t} for images and files`, `${who} changed a place for images and files`)
    case 'storage.use':
      return about(target, (t) => `${who} chose ${t} for new images and files`, `${who} chose where new images and files go`)
    case 'storage.delete':
      return about(target, (t) => `${who} removed the place ${t} for images and files`, `${who} removed a place for images and files`)
    case 'webhook.create':
      return about(target, (t) => `${who} added the webhook ${t}`, `${who} added a webhook`)
    case 'webhook.update':
      return about(target, (t) => `${who} changed the webhook ${t}`, `${who} changed a webhook`)
    case 'webhook.delete':
      return about(target, (t) => `${who} deleted the webhook ${t}`, `${who} deleted a webhook`)
    case 'webhook.rotate':
      return about(target, (t) => `${who} made a new secret for the webhook ${t}`, `${who} made a new secret for a webhook`)
    case 'webhook.test':
      return about(target, (t) => `${who} sent a test event to the webhook ${t}`, `${who} sent a test event to a webhook`)
    case 'webhook.redeliver':
      return about(target, (t) => `${who} sent an event to the webhook ${t} again`, `${who} sent an event to a webhook again`)
    case 'backup.target_add':
      return about(target, (t) => `${who} added the place ${t} for backups`, `${who} added a place for backups`)
    case 'backup.target_update':
      return about(target, (t) => `${who} changed the place ${t} for backups`, `${who} changed a place for backups`)
    case 'backup.target_remove':
      return about(target, (t) => `${who} removed the place ${t} for backups`, `${who} removed a place for backups`)
    case 'backup.run_request':
      return about(target, (t) => `${who} started a backup to ${t}`, `${who} started a backup`)
    case 'backup.run':
      return about(target, (t) => `${who} backed up to ${t}`, `${who} made a backup`)
    case 'backup.recovery_key_shown':
      return `${who} looked at the recovery key of the backups`
    case 'backup.recovery_key_confirmed':
      return `${who} confirmed that the recovery key of the backups is kept safe`
    case 'update.start':
      return about(target, (t) => `${who} started the update to version ${t}`, `${who} started an update`)
    case 'update.settings':
      return `${who} changed how OwnCMS updates`
    case 'type.create':
      return about(target, (t) => `${who} added the content type ${t}`, `${who} added a content type`)
    case 'type.update':
      return about(target, (t) => `${who} changed the content type ${t}`, `${who} changed a content type`)
    case 'type.delete':
      return about(target, (t) => `${who} deleted the content type ${t}`, `${who} deleted a content type`)
    case 'entry.create':
      return about(target, (t) => `${who} wrote ${t}`, `${who} wrote an entry`)
    case 'entry.create-publish':
      return about(target, (t) => `${who} wrote and published ${t}`, `${who} wrote and published an entry`)
    case 'entry.update':
      return about(target, (t) => `${who} changed ${t}`, `${who} changed an entry`)
    case 'entry.publish':
      return about(target, (t) => `${who} published ${t}`, `${who} published an entry`)
    case 'entry.unpublish':
      return about(target, (t) => `${who} took ${t} offline`, `${who} took an entry offline`)
    case 'entry.archive':
      return about(target, (t) => `${who} archived ${t}`, `${who} archived an entry`)
    case 'entry.unarchive':
      return about(target, (t) => `${who} took ${t} out of the archive`, `${who} took an entry out of the archive`)
    case 'entry.delete':
      return about(target, (t) => `${who} moved ${t} to the bin`, `${who} moved an entry to the bin`)
    case 'entry.restore':
      return about(target, (t) => `${who} restored ${t} from the bin`, `${who} restored an entry from the bin`)
    case 'entry.revert':
      return about(target, (t) => `${who} went back to an earlier version of ${t}`, `${who} went back to an earlier version of an entry`)
    default:
      return about(target, (t) => `${who} made a change to ${t}`, `${who} made a change`)
  }
}
