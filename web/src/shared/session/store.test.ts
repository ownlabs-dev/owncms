import { afterEach, describe, expect, it, vi } from 'vitest'
import { codeErrorMessage, signInErrorMessage } from './messages.ts'
import {
  changePassword,
  completeSetup,
  getSessionState,
  loadSession,
  signIn,
  signOutNow,
  SIGNED_OUT_NOTICE,
  toSessionState,
  verifySignIn,
} from './store.ts'
import type { User } from './types.ts'
import { ApiError, request } from '../api/index.ts'

const anna: User = { id: '1', email: 'anna@example.com', role: 'admin', created_at: '2026-01-01T00:00:00Z', all_sites: true, sites: [], password_change: false, two_factor: false }

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

function mockFetch(...responses: Array<Response | Error>) {
  const queue = [...responses]
  const fn = vi.fn(async (_url: string, _init?: RequestInit) => {
    const next = queue.shift() ?? json({})
    if (next instanceof Error) throw next
    return next
  })
  vi.stubGlobal('fetch', fn)
  return fn
}

const call = (fn: ReturnType<typeof mockFetch>, index: number) => fn.mock.calls[index] as [string, RequestInit]

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('toSessionState', () => {
  it('maps the three states the server can report', () => {
    expect(toSessionState({ setup_required: true, user: null, version: '1' })).toEqual({ status: 'setup' })
    expect(toSessionState({ setup_required: false, user: null, version: '1' })).toEqual({ status: 'signedOut', notice: null })
    expect(toSessionState({ setup_required: false, user: anna, version: '1' })).toEqual({ status: 'signedIn', user: anna })
  })
})

describe('session', () => {
  it('reports an unreachable server instead of a sign-in screen', async () => {
    mockFetch(new TypeError('Failed to fetch'))
    await loadSession()
    expect(getSessionState()).toMatchObject({ status: 'unreachable', message: expect.stringMatching(/can't reach/i) })
  })

  it('creates the first admin with the setup code', async () => {
    const fetch = mockFetch(json(anna, 201))
    await completeSetup('ABCD-EFGH', 'anna@example.com', 'a long password')
    const [url, init] = call(fetch, 0)
    expect(url).toBe('/api/setup')
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({ code: 'ABCD-EFGH', email: 'anna@example.com', password: 'a long password' })
    expect(getSessionState()).toEqual({ status: 'signedIn', user: anna })
  })

  it('signs in and out', async () => {
    const fetch = mockFetch(json(anna), new Response(null, { status: 204 }))
    await signIn('anna@example.com', 'a long password')
    expect(call(fetch, 0)[0]).toBe('/api/session')
    expect(getSessionState()).toEqual({ status: 'signedIn', user: anna })
    await signOutNow()
    expect(call(fetch, 1)[1].method).toBe('DELETE')
    expect(getSessionState()).toEqual({ status: 'signedOut', notice: null })
  })

  it('asks for a code after the password when two-factor sign-in is on', async () => {
    await signOutNow().catch(() => {})
    const withCode = { ...anna, two_factor: true }
    const fetch = mockFetch(
      json({ error: 'Enter the code from your authenticator app or one of your backup codes', code: 'two_factor_required' }, 202),
      json(withCode),
    )
    expect(await signIn('anna@example.com', 'a long password')).toBe('codeNeeded')
    expect(getSessionState().status).not.toBe('signedIn')
    await verifySignIn('123456')
    const [url, init] = call(fetch, 1)
    expect(url).toBe('/api/session/two-factor')
    expect(JSON.parse(String(init.body))).toEqual({ code: '123456' })
    expect(getSessionState()).toEqual({ status: 'signedIn', user: withCode })
  })

  it('signs out with a notice when a request finds the session gone', async () => {
    mockFetch(json(anna), json({ error: 'Sign in first' }, 401))
    await signIn('anna@example.com', 'a long password')
    await expect(request('/tokens')).rejects.toThrow()
    expect(getSessionState()).toEqual({ status: 'signedOut', notice: SIGNED_OUT_NOTICE })
  })

  it('keeps the session when only the current password was wrong', async () => {
    const fetch = mockFetch(
      json(anna),
      json({ error: 'The current password is wrong' }, 401),
      json({ setup_required: false, user: anna, version: '1' }),
    )
    await signIn('anna@example.com', 'a long password')
    await expect(changePassword('wrong', 'another long password')).rejects.toThrow(/current password/)
    expect(call(fetch, 1)[0]).toBe('/api/session/password')
    expect(getSessionState()).toEqual({ status: 'signedIn', user: anna })
  })
})

describe('signInErrorMessage', () => {
  it('explains a wrong combination', async () => {
    mockFetch(json({ error: 'wrong' }, 401))
    const error = await signIn('a@b.c', 'x').catch((e: unknown) => e)
    expect(signInErrorMessage(error)).toMatch(/don't match/)
  })
})

describe('choosing their own password', () => {
  it('goes to that step first when an administrator set the password', () => {
    const given = { ...anna, password_change: true }
    expect(toSessionState({ setup_required: false, user: given, version: '1' })).toEqual({ status: 'passwordChange', user: given })
  })

  it('goes there too when the server refuses a request for it', async () => {
    mockFetch(json({ setup_required: false, user: anna, version: '1' }))
    await loadSession()
    expect(getSessionState()).toMatchObject({ status: 'signedIn' })
    mockFetch(json({ error: 'choose your own password first', code: 'password_change_required' }, 403))
    await expect(request('/sites')).rejects.toMatchObject({ status: 403 })
    expect(getSessionState()).toMatchObject({ status: 'passwordChange', user: { password_change: true } })
  })
})

describe('codeErrorMessage', () => {
  it('explains a code that did not work and a sign-in that took too long', () => {
    expect(codeErrorMessage(new ApiError(401, 'the code is wrong', 'invalid_code'))).toMatch(/didn't work/)
    expect(codeErrorMessage(new ApiError(401, 'too long', 'sign_in_expired'))).toMatch(/took too long/)
  })
})
