import type { NewStorage, SecretName, Storage, StorageKind, StorageSecrets, StorageSettings } from './types.ts'

export const KIND_LABEL: Record<StorageKind, string> = {
  local: 'Data directory',
  s3: 'Object storage (S3-compatible)',
  sftp: 'Server over SFTP',
}

export const SECRET_LABEL: Record<SecretName, string> = {
  secret_access_key: 'secret key',
  password: 'password',
  private_key: 'private key',
  private_key_passphrase: 'passphrase of the private key',
}

// Where a place keeps the files, in a few words.
export function whereText(settings: StorageSettings): string {
  switch (settings.kind) {
    case 's3': {
      const bucket = settings.prefix ? `${settings.bucket}/${settings.prefix}` : (settings.bucket ?? '')
      const at = settings.endpoint ? settings.endpoint : `Amazon, region ${settings.region ?? ''}`
      return `Bucket ${bucket} at ${at}`
    }
    case 'sftp':
      return `${settings.user ?? ''}@${settings.addr ?? ''} in ${settings.root ? settings.root : 'the home folder'}`
    default:
      return 'In the data directory on this server'
  }
}

export function countText(n: number): string {
  if (n === 0) return 'No images or files'
  if (n === 1) return '1 image or file'
  return `${n.toLocaleString('en')} images and files`
}

// Why a place can't be removed now, or null when it can.
export function removeBlocked(storage: Storage): string | null {
  if (storage.id === 'local') return 'The data directory is always there.'
  if (storage.current) return 'New images and files go here. Choose another place for them first.'
  if (storage.media > 0) return `It keeps ${countText(storage.media).toLowerCase()}. Only an empty place can be removed.`
  return null
}

// What the form holds, every field as text.
export type StorageDraft = {
  name: string
  kind: 's3' | 'sftp'
  endpoint: string
  region: string
  bucket: string
  prefix: string
  pathStyle: boolean
  accessKeyId: string
  secretAccessKey: string
  addr: string
  user: string
  password: string
  privateKey: string
  passphrase: string
  hostKeys: string
  root: string
  use: boolean
}

export const emptyDraft: StorageDraft = {
  name: '',
  kind: 's3',
  endpoint: '',
  region: '',
  bucket: '',
  prefix: '',
  pathStyle: false,
  accessKeyId: '',
  secretAccessKey: '',
  addr: '',
  user: '',
  password: '',
  privateKey: '',
  passphrase: '',
  hostKeys: '',
  root: '',
  use: true,
}

export function draftOf(storage: Storage): StorageDraft {
  const s = storage.settings
  return {
    ...emptyDraft,
    name: storage.name,
    kind: s.kind === 'sftp' ? 'sftp' : 's3',
    endpoint: s.endpoint ?? '',
    region: s.region ?? '',
    bucket: s.bucket ?? '',
    prefix: s.prefix ?? '',
    pathStyle: s.path_style ?? false,
    accessKeyId: s.access_key_id ?? '',
    addr: s.addr ?? '',
    user: s.user ?? '',
    hostKeys: (s.host_keys ?? []).join('\n'),
    root: s.root ?? '',
    use: storage.current,
  }
}

export type DraftErrors = Partial<Record<keyof StorageDraft, string>>

// Checks what the server would refuse anyway, so the person sees it next to the field. saved are the
// secrets already kept (when changing a place): those may stay empty.
export function validateDraft(d: StorageDraft, saved: SecretName[] = []): DraftErrors {
  const e: DraftErrors = {}
  if (!d.name.trim()) e.name = 'Give the place a name.'
  if (d.kind === 's3') {
    if (!d.region.trim()) e.region = 'Enter the region, such as eu-central-1 or fsn1.'
    if (!d.bucket.trim()) e.bucket = 'Enter the bucket.'
    if (!d.accessKeyId.trim()) e.accessKeyId = 'Enter the access key.'
    if (!d.secretAccessKey && !saved.includes('secret_access_key')) e.secretAccessKey = 'Enter the secret key.'
    const endpoint = d.endpoint.trim()
    if (endpoint && !/^https?:\/\/[^\s/]+\/?$/.test(endpoint)) {
      e.endpoint = 'Enter the address of the service, such as https://fsn1.your-objectstorage.com.'
    }
  } else {
    if (!d.addr.trim()) e.addr = 'Enter the server, such as storage.example.com or storage.example.com:23.'
    if (!d.user.trim()) e.user = 'Enter the user name.'
    const hasLogin = d.password || d.privateKey.trim() || saved.includes('password') || saved.includes('private_key')
    if (!hasLogin) e.password = 'Enter a password or a private key.'
    if (!hostKeyLines(d.hostKeys).length) e.hostKeys = "Enter the server's public key."
  }
  return e
}

function hostKeyLines(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#'))
}

export function settingsOf(d: StorageDraft): StorageSettings {
  if (d.kind === 's3') {
    return {
      kind: 's3',
      endpoint: d.endpoint.trim(),
      region: d.region.trim(),
      bucket: d.bucket.trim(),
      prefix: d.prefix.trim(),
      path_style: d.pathStyle,
      access_key_id: d.accessKeyId.trim(),
    }
  }
  return { kind: 'sftp', addr: d.addr.trim(), user: d.user.trim(), host_keys: hostKeyLines(d.hostKeys), root: d.root.trim() }
}

// Only the secrets typed in: empty ones keep what is saved.
export function secretsOf(d: StorageDraft): StorageSecrets {
  const s: StorageSecrets = {}
  if (d.kind === 's3') {
    if (d.secretAccessKey) s.secret_access_key = d.secretAccessKey
  } else {
    if (d.password) s.password = d.password
    if (d.privateKey.trim()) s.private_key = d.privateKey.trim() + '\n'
    if (d.passphrase) s.private_key_passphrase = d.passphrase
  }
  return s
}

export function newStorageOf(d: StorageDraft): NewStorage {
  return { name: d.name.trim(), settings: settingsOf(d), secrets: secretsOf(d), use: d.use }
}
