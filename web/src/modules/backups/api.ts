import { encodeSegment, request } from '../../shared/api/index.ts'
import type { BackupRun, BackupStatus, NewPlace, Place, PlaceAdded, PlaceChange, PlaceSecrets, PlaceSettings, Snapshot, TestResult } from './types.ts'

export const backupsKey = ['backups'] as const
export const runsKey = (id: string) => ['backups', id, 'runs'] as const
export const snapshotsKey = (id: string) => ['backups', id, 'snapshots'] as const

export const backupStatus = () => request<BackupStatus>('/backups')

export const runsOf = async (id: string) => (await request<BackupRun[] | null>(`/backups/targets/${encodeSegment(id)}/runs`)) ?? []

export const snapshotsOf = async (id: string) =>
  (await request<Snapshot[] | null>(`/backups/targets/${encodeSegment(id)}/snapshots`)) ?? []

export const testSettings = (input: { settings: PlaceSettings; secrets: PlaceSecrets }) =>
  request<TestResult>('/backups/test', { method: 'POST', body: input })

export const addPlace = (input: NewPlace) => request<PlaceAdded>('/backups/targets', { method: 'POST', body: input })

export const changePlace = ({ id, ...change }: PlaceChange & { id: string }) =>
  request<Place>(`/backups/targets/${encodeSegment(id)}`, { method: 'PATCH', body: change })

export const removePlace = (id: string) => request<void>(`/backups/targets/${encodeSegment(id)}`, { method: 'DELETE' })

export const backUpNow = (id: string) => request<Place>(`/backups/targets/${encodeSegment(id)}/run`, { method: 'POST' })

export const testPlace = (id: string) => request<TestResult>(`/backups/targets/${encodeSegment(id)}/test`, { method: 'POST' })

export const recoveryKey = async () => (await request<{ recovery_key: string }>('/backups/recovery-key')).recovery_key

export const confirmRecoveryKey = () => request<void>('/backups/recovery-key/confirm', { method: 'POST' })
