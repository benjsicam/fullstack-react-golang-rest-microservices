import { describe, expect, it, vi } from 'vitest'

import { ERROR_CODES, ApiRequestError } from './errors'
import { createQueryClient } from './query-client'

const unauthenticated = new ApiRequestError(401, { statusCode: 401, code: ERROR_CODES.UNAUTHENTICATED, message: 'Unauthorized' })

describe('createQueryClient', () => {
  it('reports a query or mutation refused for want of a session', async () => {
    const onUnauthenticated = vi.fn()
    const client = createQueryClient(onUnauthenticated)

    await client.fetchQuery({ queryKey: ['private'], queryFn: () => Promise.reject(unauthenticated) }).catch(() => undefined)
    await client
      .getMutationCache()
      .build(client, { mutationFn: () => Promise.reject(unauthenticated) })
      .execute(undefined)
      .catch(() => undefined)
    await client.fetchQuery({ queryKey: ['other'], queryFn: () => Promise.reject(new ApiRequestError(404, { statusCode: 404, code: ERROR_CODES.NOT_FOUND, message: 'Nope' })) }).catch(() => undefined)

    expect(onUnauthenticated).toHaveBeenCalledTimes(2)
    expect(onUnauthenticated).toHaveBeenCalledWith(client)
  })

  it('retries network failures only', () => {
    const retry = createQueryClient().getDefaultOptions().queries?.retry as (count: number, error: unknown) => boolean

    expect(retry(0, new ApiRequestError())).toBe(true)
    expect(retry(2, new ApiRequestError())).toBe(false)
    expect(retry(0, unauthenticated)).toBe(false)
  })

  it('does nothing by default when the session has ended', async () => {
    const client = createQueryClient()

    await expect(client.fetchQuery({ queryKey: ['private'], queryFn: () => Promise.reject(unauthenticated) })).rejects.toBe(unauthenticated)
  })
})
