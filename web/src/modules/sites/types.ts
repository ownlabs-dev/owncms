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
