import { encodeSegment, request } from '../../shared/api/index.ts'
import type { NewStorage, Storage, StorageChange } from './types.ts'

export const storagesKey = ['storage'] as const

export async function listStorages(): Promise<Storage[]> {
  return (await request<Storage[] | null>('/storages')) ?? []
}

export const addStorage = (input: NewStorage) => request<Storage>('/storages', { method: 'POST', body: input })

export const changeStorage = ({ id, ...change }: StorageChange & { id: string }) =>
  request<Storage>(`/storages/${encodeSegment(id)}`, { method: 'PATCH', body: change })

export const chooseForNewFiles = (id: string) => request<void>(`/storages/${encodeSegment(id)}/use`, { method: 'POST' })

export const checkStorage = (id: string) => request<{ ok: boolean }>(`/storages/${encodeSegment(id)}/check`, { method: 'POST' })

export const removeStorage = (id: string) => request<void>(`/storages/${encodeSegment(id)}`, { method: 'DELETE' })
