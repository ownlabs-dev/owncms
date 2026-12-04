// A website whose content OwnCMS keeps (internal/control/sites.go).
export type Site = {
  id: string
  // Names the site in addresses of its content; unique.
  key: string
  name: string
  languages: string[]
  default_language: string
  // Published content can be read by anyone (false: only with a read key).
  public: boolean
  // How many earlier versions of each entry are kept; 0 keeps all.
  keep_revisions: number
  // Sent back with a change, so a change someone else made in between isn't overwritten.
  version: number
  created_at: string
  updated_at: string
}

export type NewSite = {
  name: string
  key: string
  languages: string[]
  default_language: string
  public: boolean
}

export type SiteChange = Partial<Omit<NewSite, 'key' | 'name'>> & { key?: string; name?: string; keep_revisions?: number; version: number }

// A key a website reads this site's content with (internal/control/contentkeys.go): "read" reads what is
// published, "preview" the drafts too.
export type KeyKind = 'read' | 'preview'

export type WebsiteKey = {
  id: string
  name: string
  kind: KeyKind
  created_at: string
  created_by: string
  last_used_at: string | null
}

// A key just made: `key` is the secret, shown this once.
export type NewWebsiteKey = WebsiteKey & { key: string }
