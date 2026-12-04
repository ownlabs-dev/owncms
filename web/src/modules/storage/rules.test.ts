import { describe, expect, it } from 'vitest'
import { countText, draftOf, emptyDraft, newStorageOf, removeBlocked, secretsOf, validateDraft, whereText } from './rules.ts'
import type { Storage } from './types.ts'

const bucket: Storage = {
  id: 's1',
  name: 'Bucket',
  settings: { kind: 's3', endpoint: 'https://fsn1.example.com', region: 'fsn1', bucket: 'media', prefix: 'cms', access_key_id: 'AK' },
  secrets_set: ['secret_access_key'],
  current: false,
  media: 0,
  version: 2,
}

describe('storage rules', () => {
  it('says where a place keeps files', () => {
    expect(whereText(bucket.settings)).toBe('Bucket media/cms at https://fsn1.example.com')
    expect(whereText({ kind: 's3', region: 'eu-central-1', bucket: 'b' })).toBe('Bucket b at Amazon, region eu-central-1')
    expect(whereText({ kind: 'sftp', user: 'u1', addr: 'box:23', root: 'owncms' })).toBe('u1@box:23 in owncms')
    expect(whereText({ kind: 'sftp', user: 'u1', addr: 'box' })).toBe('u1@box in the home folder')
    expect(whereText({ kind: 'local' })).toBe('In the data directory on this server')
  })

  it('counts the files', () => {
    expect(countText(0)).toBe('No images or files')
    expect(countText(1)).toBe('1 image or file')
    expect(countText(1200)).toBe('1,200 images and files')
  })

  it('says why a place stays', () => {
    expect(removeBlocked({ ...bucket, id: 'local' })).toMatch(/always there/)
    expect(removeBlocked({ ...bucket, current: true })).toMatch(/Choose another place/)
    expect(removeBlocked({ ...bucket, media: 3 })).toBe('It keeps 3 images and files. Only an empty place can be removed.')
    expect(removeBlocked(bucket)).toBeNull()
  })

  it('checks a new place before sending it', () => {
    expect(validateDraft(emptyDraft)).toEqual({
      name: 'Give the place a name.',
      region: 'Enter the region, such as eu-central-1 or fsn1.',
      bucket: 'Enter the bucket.',
      accessKeyId: 'Enter the access key.',
      secretAccessKey: 'Enter the secret key.',
    })
    const sftp = { ...emptyDraft, name: 'Box', kind: 'sftp' as const, addr: 'box', user: 'u' }
    expect(validateDraft(sftp)).toEqual({ password: 'Enter a password or a private key.', hostKeys: "Enter the server's public key." })
    expect(validateDraft({ ...sftp, privateKey: 'KEY', hostKeys: '# comment\nbox ssh-ed25519 AAAA' })).toEqual({})
    expect(validateDraft({ ...emptyDraft, name: 'x', region: 'r', bucket: 'b', accessKeyId: 'a', secretAccessKey: 's', endpoint: 'fsn1' }).endpoint).toMatch(
      /address of the service/,
    )
  })

  it('keeps saved secrets when changing a place', () => {
    const draft = draftOf(bucket)
    expect(draft.secretAccessKey).toBe('')
    expect(validateDraft(draft, bucket.secrets_set)).toEqual({})
    expect(secretsOf(draft)).toEqual({})
    expect(secretsOf({ ...draft, secretAccessKey: 'new' })).toEqual({ secret_access_key: 'new' })
  })

  it('sends only the fields of the kind', () => {
    const sftp = { ...emptyDraft, name: ' Box ', kind: 'sftp' as const, addr: 'box:23', user: 'u', password: 'p', hostKeys: 'k1\n\nk2', use: false }
    expect(newStorageOf(sftp)).toEqual({
      name: 'Box',
      settings: { kind: 'sftp', addr: 'box:23', user: 'u', host_keys: ['k1', 'k2'], root: '' },
      secrets: { password: 'p' },
      use: false,
    })
  })
})
