// The names of OwnCMS's areas. The sidebar, page titles and links in text all use these, so an area is
// called the same everywhere (rules in web/AGENTS.md).
export const AREA = {
  activity: 'Activity',
  backups: 'Backups',
  people: 'People',
  sites: 'Sites',
  storage: 'Storage',
  tokens: 'Access tokens',
  updates: 'Updates',
} as const

// What the header buttons of the lists say. "Add …" creates something.
export const ADD = {
  backup: 'Add a place for backups',
  contentType: 'Add content type',
  entry: 'Write a new entry',
  person: 'Add person',
  site: 'Add site',
  storage: 'Add a place',
  token: 'Add access token',
} as const
