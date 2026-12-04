// The names of OwnCMS's areas. The sidebar, page titles and links in text all use these, so an area is
// called the same everywhere (rules in web/AGENTS.md).
export const AREA = {
  activity: 'Activity',
  people: 'People',
  sites: 'Sites',
  tokens: 'Access tokens',
} as const

// What the header buttons of the lists say. "Add …" creates something.
export const ADD = {
  person: 'Add person',
  site: 'Add site',
  token: 'Add access token',
} as const
