import { describe, expect, it } from 'vitest'
import { describeActivity, describeActor, describeDetail, nextLimit } from './sentences.ts'

const entry = (action: string, target = '') => ({ actor: 'anna', action, target })

describe('describeActivity', () => {
  it.each([
    ['setup', 'anna@example.com', 'anna set up OwnCMS'],
    ['token.create', 'Claude', 'anna added the access token Claude'],
    ['token.delete', 'Claude', 'anna deleted the access token Claude'],
    ['key.create', 'Blog / Website', 'anna made the key for websites Blog / Website'],
    ['key.delete', 'Blog / Website', 'anna revoked the key for websites Blog / Website'],
    ['medium.upload', 'Blog / team.png', 'anna uploaded Blog / team.png'],
    ['medium.update', 'Blog / team.png', 'anna changed Blog / team.png'],
    ['medium.delete', 'Blog / team.png', 'anna deleted Blog / team.png'],
    ['storage.create', 'Bucket', 'anna added the place Bucket for images and files'],
    ['storage.update', 'Bucket', 'anna changed the place Bucket for images and files'],
    ['storage.use', 'Data directory', 'anna chose Data directory for new images and files'],
    ['storage.delete', 'Bucket', 'anna removed the place Bucket for images and files'],
    ['webhook.create', 'Blog / Rebuild', 'anna added the webhook Blog / Rebuild'],
    ['webhook.update', 'Blog / Rebuild', 'anna changed the webhook Blog / Rebuild'],
    ['webhook.delete', 'Blog / Rebuild', 'anna deleted the webhook Blog / Rebuild'],
    ['webhook.rotate', 'Blog / Rebuild', 'anna made a new secret for the webhook Blog / Rebuild'],
    ['webhook.test', 'Blog / Rebuild', 'anna sent a test event to the webhook Blog / Rebuild'],
    ['webhook.redeliver', 'Blog / Rebuild', 'anna sent an event to the webhook Blog / Rebuild again'],
    ['backup.target_add', 'Storage box', 'anna added the place Storage box for backups'],
    ['backup.target_update', 'Storage box', 'anna changed the place Storage box for backups'],
    ['backup.target_remove', 'Storage box', 'anna removed the place Storage box for backups'],
    ['backup.run_request', 'Storage box', 'anna started a backup to Storage box'],
    ['backup.run', 'Storage box', 'anna backed up to Storage box'],
    ['backup.recovery_key_shown', 'recovery key', 'anna looked at the recovery key of the backups'],
    ['backup.recovery_key_confirmed', 'recovery key', 'anna confirmed that the recovery key of the backups is kept safe'],
    ['update.start', '0.2.0', 'anna started the update to version 0.2.0'],
    ['update.settings', '', 'anna changed how OwnCMS updates'],
    ['user.password', 'anna@example.com', 'anna changed their password'],
    ['user.password-reset', 'max@example.com', 'A new password was set for max@example.com'],
    ['type.create', 'Blog / Blog post', 'anna added the content type Blog / Blog post'],
    ['type.update', 'Blog / Article', 'anna changed the content type Blog / Article'],
    ['type.delete', 'Blog / Article', 'anna deleted the content type Blog / Article'],
    ['entry.create', 'Blog / Post / Hello', 'anna wrote Blog / Post / Hello'],
    ['entry.publish', 'Blog / Post / Hello', 'anna published Blog / Post / Hello'],
    ['entry.unpublish', 'Blog / Post / Hello', 'anna took Blog / Post / Hello offline'],
    ['entry.delete', 'Blog / Post / Hello', 'anna moved Blog / Post / Hello to the bin'],
    ['entry.restore', 'Blog / Post / Hello', 'anna restored Blog / Post / Hello from the bin'],
    ['entry.revert', 'Blog / Post / Hello', 'anna went back to an earlier version of Blog / Post / Hello'],
  ])('describes %s', (action, target, sentence) => {
    expect(describeActivity(entry(action, target))).toBe(sentence)
  })

  it('falls back to a neutral sentence for unknown actions', () => {
    expect(describeActivity(entry('something.new', 'blog'))).toBe('anna made a change to blog')
    expect(describeActivity(entry('something.new'))).toBe('anna made a change')
  })

  it('copes with a missing target and a missing actor', () => {
    expect(describeActivity(entry('token.create'))).toBe('anna added an access token')
    expect(describeActivity({ actor: '', action: 'token.create', target: '' })).toBe('Someone added an access token')
  })
})

describe('describeActor', () => {
  it('names the person, the assistant they let act, and OwnCMS itself', () => {
    expect(describeActor('anna@example.com')).toBe('anna@example.com')
    expect(describeActor('anna@example.com via token Claude')).toBe('anna@example.com through Claude')
    expect(describeActor('system')).toBe('OwnCMS')
    expect(describeActor('')).toBe('Someone')
  })
})

describe('describeDetail', () => {
  it.each([
    ['setup', 'first admin created', ''],
    ['token.create', 'write access, expires after 90 days', 'Read and change · Stops working after 90 days'],
    ['token.create', 'read access, never expires', 'Read only · Never expires'],
    ['key.create', 'read', 'Reads what is published'],
    ['key.delete', 'preview', 'Also reads drafts, for previews'],
    ['medium.upload', 'image/png, 820 KB', 'PNG image · 820 KB'],
    ['storage.create', 'S3 bucket media/site at https://fsn1.your-objectstorage.com', 'Object storage: bucket media/site at https://fsn1.your-objectstorage.com'],
    ['storage.update', 'SFTP u1@box.example.com:23 in owncms', 'Server over SFTP: u1@box.example.com:23 in owncms'],
    ['webhook.create', 'build.example.com; entry.publish, entry.delete', 'Calls build.example.com · When entries are published, deleted'],
    ['webhook.update', 'address hooks.example.com; events entry.unpublish; turned off', 'Now calls hooks.example.com · When entries are unpublished · Turned off'],
    [
      'webhook.create',
      'build.example.com; entry.publish; headers Authorization',
      'Calls build.example.com · When entries are published · Sends the headers Authorization',
    ],
    ['webhook.update', 'headers Authorization, X-Api-Key', 'Sends the headers Authorization, X-Api-Key'],
    ['webhook.update', 'no headers', 'Sends no extra headers'],
    ['webhook.delete', 'build.example.com', 'Called build.example.com'],
    ['webhook.redeliver', 'entry.publish', 'Published'],
    ['medium.upload', 'image/svg+xml, 2 KB', 'Drawing · 2 KB'],
    ['backup.target_add', 'the folder /srv/backups; the recovery key was shown and waits to be confirmed as kept safe', 'Folder /srv/backups on this server · The recovery key was shown and waits to be confirmed as kept safe'],
    ['backup.target_add', 'S3 bucket backups/cms at https://fsn1.your-objectstorage.com, with the backups already there', 'Object storage: bucket backups/cms at https://fsn1.your-objectstorage.com, with the backups already there'],
    ['backup.target_update', 'name Box; daily at 01:00, 13:00; keep the newest 3, 7 daily, 4 weekly, 6 monthly', 'Renamed to Box · Backs up every day at 01:00, 13:00 · Keeps the newest 3, 7 daily, 4 weekly, 6 monthly'],
    ['backup.target_update', 'only when asked', 'Backs up only when asked'],
    ['backup.target_remove', 'the backups on it were kept', 'The backups there were kept'],
    ['backup.run', 'backup 20261207T030000Z-ab12 (scheduled): 12 files, 3.0 MB; 1.2 MB new, 900 KB uploaded; 2 old backups removed', 'On schedule · 12 files, 3.0 MB · 2 old backups removed'],
    ['backup.run', 'backup failed (asked for): the place did not answer in time', 'Started by hand · Failed: the place did not answer in time'],
    ['backup.recovery_key_shown', 'shown; nobody confirmed yet that it is kept safe', ''],
    ['medium.upload', 'application/pdf, 3.4 MB', 'PDF document · 3.4 MB'],
    ['user.password-reset', 'on the command line', 'On the server itself'],
    ['update.start', 'from 0.1.0 with the update container', 'From version 0.1.0 · on this server by itself'],
    ['update.start', 'from 0.1.0 with the deploy hook', 'From version 0.1.0 · through the hosting platform'],
    ['update.settings', 'does not look for new versions', 'No longer looks for new versions'],
    [
      'update.settings',
      'deploy hook https://coolify.example.com; deploy hook token changed; updates with the deploy hook',
      'Calls https://coolify.example.com · New token for the hosting platform · Updates through the hosting platform',
    ],
    ['update.settings', 'deploy hook removed; deploy hook token removed', 'Address of the hosting platform removed · Token for the hosting platform removed'],
    ['unknown.action', 'raw', 'raw'],
  ])('%s %s', (action, detail, want) => {
    expect(describeDetail({ action, detail })).toBe(want)
  })
})

describe('nextLimit', () => {
  it('steps from 50 to 100 to 200 and then stops', () => {
    expect(nextLimit(50)).toBe(100)
    expect(nextLimit(100)).toBe(200)
    expect(nextLimit(200)).toBeNull()
  })
})

describe('sites', () => {
  it('describes adding, changing and deleting a site', () => {
    expect(describeActivity({ actor: 'ada@example.com', action: 'site.create', target: 'Blog' })).toBe(
      'ada@example.com added the site Blog',
    )
    expect(describeActivity({ actor: 'ada@example.com via token Claude', action: 'site.update', target: 'Blog' })).toBe(
      'ada@example.com through Claude changed the site Blog',
    )
    expect(describeActivity({ actor: 'ada@example.com', action: 'site.delete', target: 'Blog' })).toBe(
      'ada@example.com deleted the site Blog',
    )
  })

  it('says what changed in words', () => {
    expect(describeDetail({ action: 'site.create', detail: 'key blog, languages de, en' })).toBe('Short name blog · de, en')
    expect(
      describeDetail({
        action: 'site.update',
        detail: 'name Our blog; key our-blog; languages de, en (default en); published content only with a read key',
      }),
    ).toBe('Renamed to Our blog · Short name now our-blog · Languages de, en, written first in en · Published content only with a key')
    expect(describeDetail({ action: 'site.delete', detail: 'key blog' })).toBe('')
  })
})

describe('people', () => {
  it.each([
    ['user.create', 'eli@example.com', 'anna added eli@example.com'],
    ['user.access', 'eli@example.com', 'anna changed what eli@example.com may do'],
    ['user.password-set', 'eli@example.com', 'anna set a new password for eli@example.com'],
    ['user.delete', 'eli@example.com', 'anna removed eli@example.com'],
  ])('describes %s', (action, target, sentence) => {
    expect(describeActivity(entry(action, target))).toBe(sentence)
  })

  it.each([
    ['user.create', 'editor of Blog, Shop', 'Editor of Blog, Shop'],
    ['user.access', 'admin of all sites', 'Administrator of all sites'],
    ['user.access', 'admin of some sites', 'Administrator of some sites'],
  ])('%s %s', (action, detail, want) => {
    expect(describeDetail({ action, detail })).toBe(want)
  })
})

describe('two-factor sign-in', () => {
  it.each([
    ['user.two-factor-on', 'anna turned on two-factor sign-in'],
    ['user.two-factor-off', 'anna turned off two-factor sign-in'],
    ['user.backup-codes', 'anna made new backup codes'],
  ])('describes %s', (action, sentence) => {
    expect(describeActivity(entry(action, 'anna@example.com'))).toBe(sentence)
  })

  it.each([
    ['user.password-set', 'two-factor sign-in turned off', 'The code from an app is no longer asked for'],
    [
      'user.password-reset',
      'on the command line; two-factor sign-in turned off',
      'On the server itself · The code from an app is no longer asked for',
    ],
  ])('%s %s', (action, detail, want) => {
    expect(describeDetail({ action, detail })).toBe(want)
  })
})

describe('content type details', () => {
  it('says what changed in words', () => {
    expect(describeDetail({ action: 'type.create', detail: 'key blog_post' })).toBe('Short name blog_post')
    expect(describeDetail({ action: 'type.update', detail: 'name Article, description, fields' })).toBe(
      'Renamed to Article · New description · Fields changed',
    )
    expect(describeDetail({ action: 'type.delete', detail: 'key post' })).toBe('')
  })
})

describe('entry details', () => {
  it('quotes the reason given', () => {
    expect(describeDetail({ action: 'entry.update', detail: 'fix a typo' })).toBe('“fix a typo”')
    expect(describeDetail({ action: 'entry.restore', detail: '' })).toBe('')
  })

  it('says when a change of fields removed values', () => {
    expect(describeDetail({ action: 'type.update', detail: 'fields, values removed from 3 entries' })).toBe(
      'Fields changed · Values removed from 3 entries',
    )
  })
})

describe('revisions', () => {
  it('describes how many versions a site keeps', () => {
    expect(describeDetail({ action: 'site.update', detail: 'the newest 20 revisions kept' })).toBe('The newest 20 versions of each entry are kept')
    expect(describeDetail({ action: 'site.update', detail: 'all revisions kept' })).toBe('Every earlier version is kept')
    expect(describeDetail({ action: 'entry.revert', detail: 'back to revision 3' })).toBe('“back to revision 3”')
  })
})
