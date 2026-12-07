// A person signed in to the administration. Admins manage everything; editors write and publish entries
// and media. Adding and deleting sites, people and the activity log stay with admins of all sites.
export type User = {
  id: string
  email: string
  role: 'admin' | 'editor'
  created_at: string
  // Works on every site, or only on the sites with these ids.
  all_sites: boolean
  sites: string[]
  // An administrator set the password: the person chooses their own before anything else.
  password_change: boolean
  // Signs in with a code from an authenticator app after the password.
  two_factor: boolean
}

export type SessionInfo = {
  setup_required: boolean
  user: User | null
  version: string
  // Signed in: whether webhooks may call addresses in the local network (a setting for trying them out).
  webhooks_allow_private?: boolean
}
