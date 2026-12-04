export type StorageKind = 'local' | 's3' | 'sftp'

// What is not secret about a place; only the fields of its kind are used.
export type StorageSettings = {
  kind: StorageKind
  endpoint?: string
  region?: string
  bucket?: string
  prefix?: string
  path_style?: boolean
  access_key_id?: string
  addr?: string
  user?: string
  host_keys?: string[]
  root?: string
}

export type SecretName = 'secret_access_key' | 'password' | 'private_key' | 'private_key_passphrase'

// Keys and passwords: sent, never shown again. In a change an empty one keeps what is saved.
export type StorageSecrets = Partial<Record<SecretName, string>>

export type Storage = {
  id: string
  name: string
  settings: StorageSettings
  secrets_set: SecretName[]
  current: boolean
  media: number
  version: number
  created_at?: string
  created_by?: string
  updated_at?: string
}

export type NewStorage = { name: string; settings: StorageSettings; secrets: StorageSecrets; use: boolean }

export type StorageChange = { version: number; name: string; settings: StorageSettings; secrets: StorageSecrets }
