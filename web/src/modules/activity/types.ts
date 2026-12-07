export type Activity = {
  at: string
  actor: string
  action: string
  target: string
  detail: string
  // What the target is, sent only while it still exists.
  targetKind?: 'token' | 'user' | 'site' | 'storage'
}
