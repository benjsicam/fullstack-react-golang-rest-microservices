import { describe, expect, it, vi } from 'vitest'

import { fetchViewer } from '../auth/auth.api'
import { deletePost } from '../posts/posts.api'
import { failure, mockApi, noContent, ok } from '../testing/api'
import { viewer } from '../testing/fixtures'
import { CSRF_HEADER } from './api.constants'
import { api, request } from './client'
import { ApiRequestError, ERROR_CODES } from './errors'

describe('request', () => {
  it('calls the gateway under /api on the page origin, with the cookies and the CSRF header, and resolves with the data', async () => {
    const { requests } = mockApi({ getProfile: () => ok(viewer) })

    await expect(fetchViewer()).resolves.toEqual(viewer)

    const [sent] = requests()

    expect(sent.url).toBe(`${window.location.origin}/api/me`)
    expect(sent.method).toBe('GET')
    expect(sent.credentials).toBe('same-origin')
    expect(sent.headers.get(CSRF_HEADER)).toBe('1')
  })

  it('sends the CSRF header with a request that has no JSON body, and resolves with nothing when there is no content', async () => {
    const { requests } = mockApi({ deletePost: () => noContent() })

    await expect(deletePost('p1')).resolves.toBeUndefined()
    expect(requests()[0].headers.get(CSRF_HEADER)).toBe('1')
  })

  it('rejects with the status and error the gateway answered with', async () => {
    mockApi({ getProfile: () => failure(ERROR_CODES.NOT_FOUND, 'Record not found.') })

    await expect(fetchViewer()).rejects.toMatchObject({ status: 404, code: ERROR_CODES.NOT_FOUND, message: 'Record not found.' })
  })

  it('rejects with no status when the server is unreachable', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))

    const error = await fetchViewer().catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(ApiRequestError)
    expect(error).toMatchObject({ status: undefined, body: undefined })
  })

  it('rejects with no error body when something else answered', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<h1>Bad gateway</h1>', { status: 502 })))

    await expect(fetchViewer()).rejects.toMatchObject({ status: 502, body: undefined, code: undefined })
  })

  it('rejects when a successful answer is not the JSON it should be', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<html></html>', { status: 200, headers: { 'content-type': 'text/html' } })))

    await expect(fetchViewer()).rejects.toMatchObject({ status: 0, body: undefined })
  })

  it('refreshes an expired session and makes the call again', async () => {
    let expired = true
    const { callsOf } = mockApi({
      getProfile: () => (expired ? failure(ERROR_CODES.UNAUTHENTICATED) : ok(viewer)),
      refresh: () => {
        expired = false
        return ok(viewer)
      }
    })

    await expect(fetchViewer()).resolves.toEqual(viewer)
    expect(callsOf('getProfile')).toHaveLength(2)
  })

  it('refreshes once for the calls that find the session expired together', async () => {
    let expired = true
    const { callsOf } = mockApi({
      getProfile: () => (expired ? failure(ERROR_CODES.UNAUTHENTICATED) : ok(viewer)),
      refresh: async () => {
        await new Promise((resolve) => setTimeout(resolve, 10))
        expired = false
        return ok(viewer)
      }
    })

    await Promise.all([fetchViewer(), fetchViewer(), fetchViewer()])

    expect(callsOf('refresh')).toHaveLength(1)
  })

  it('rejects with the original error when the session cannot be refreshed', async () => {
    const { callsOf } = mockApi({ getProfile: () => failure(ERROR_CODES.UNAUTHENTICATED) })

    await expect(request(() => api.GET('/me'))).rejects.toMatchObject({ code: ERROR_CODES.UNAUTHENTICATED })
    expect(callsOf('getProfile')).toHaveLength(1)
  })
})
