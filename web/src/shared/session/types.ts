// A person signed in to the administration. Admins manage everything; editors write and publish entries
// and media.
export type User = {
  id: string
  email: string
  role: 'admin' | 'editor'
  created_at: string
}

export type SessionInfo = {
  setup_required: boolean
  user: User | null
  version: string
}
