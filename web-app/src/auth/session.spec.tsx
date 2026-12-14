import type { ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { ERROR_CODES } from '../api/errors'
import { viewer } from '../testing/fixtures'
import { failure, mockApi, ok, type Result } from '../testing/api'
import { SESSION_QUERY_KEY, useLogin, useSession } from './session'

const setup = () => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>

  return { queryClient, wrapper }
}

describe('session', () => {
  it('keeps the user who logged in when a session check sent before the login answers after it', async () => {
    let answerCheck: (result: Result) => void = () => undefined
    const { callsOf } = mockApi({ getProfile: () => new Promise<Result>((resolve) => (answerCheck = resolve)), login: () => ok(viewer) })
    const { queryClient, wrapper } = setup()

    const session = renderHook(() => useSession(), { wrapper })

    await waitFor(() => expect(callsOf('getProfile')).toHaveLength(1))

    const login = renderHook(() => useLogin(), { wrapper })

    await act(() => login.result.current.mutateAsync({ email: viewer.email, password: 'correct horse battery' }))

    answerCheck(failure(ERROR_CODES.UNAUTHENTICATED, 'Unauthorized'))
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(queryClient.getQueryData(SESSION_QUERY_KEY)).toEqual(viewer)
    expect(session.result.current.viewer).toEqual(viewer)
  })

  it('shows why a signed-out user could not be checked again, rather than show them signed out', async () => {
    const { handlers } = mockApi()
    const { wrapper } = setup()

    const session = renderHook(() => useSession(), { wrapper })

    await waitFor(() => expect(session.result.current.isPending).toBe(false))
    expect(session.result.current.error).toBeNull()

    handlers.getProfile = () => failure(ERROR_CODES.INTERNAL_SERVER_ERROR, 'Internal server error')
    act(() => session.result.current.retry())

    await waitFor(() => expect(session.result.current.error).not.toBeNull())
    expect(session.result.current.viewer).toBeNull()
  })

  it('keeps a signed-in user signed in when a check fails', async () => {
    const { handlers } = mockApi({ getProfile: () => ok(viewer) })
    const { wrapper } = setup()

    const session = renderHook(() => useSession(), { wrapper })

    await waitFor(() => expect(session.result.current.viewer).toEqual(viewer))

    handlers.getProfile = () => failure(ERROR_CODES.INTERNAL_SERVER_ERROR, 'Internal server error')
    act(() => session.result.current.retry())

    await waitFor(() => expect(session.result.current.isPending).toBe(false))
    await new Promise((resolve) => setTimeout(resolve, 10))
    expect(session.result.current.viewer).toEqual(viewer)
    expect(session.result.current.error).toBeNull()
  })
})
