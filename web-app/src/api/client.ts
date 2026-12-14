import createClient from 'openapi-fetch'

import { API_PATH, CSRF_HEADER } from './api.constants'
import { ApiRequestError, isUnauthenticated } from './errors'
import type { paths } from './generated/openapi'

/**
 * The typed client of the gateway's REST API: its paths, parameters, bodies and responses come from the OpenAPI
 * document the gateway generates from its code. Every request carries the CSRF header (a DELETE or a bodyless POST
 * has no JSON body to pass the check with) and, being same-origin, the auth cookies.
 */
export const api = createClient<paths>({
  // A full URL: Request needs one outside a browser (the tests)
  baseUrl: `${globalThis.location.origin}${API_PATH}`,
  credentials: 'same-origin',
  headers: { [CSRF_HEADER]: '1' },
  // Looked up on each request, so that a stand-in (the tests') is used
  fetch: (input) => globalThis.fetch(input)
})

/** What a call of the client resolves with. */
interface FetchResult<TData> {
  data?: TData
  error?: unknown
  response: Response
}

type Call<TData> = () => Promise<FetchResult<TData>>

const send = async <TData>(call: Call<TData>): Promise<TData> => {
  let result: FetchResult<TData>

  try {
    result = await call()
  } catch (error) {
    // A response whose body is not the JSON it claims to be came from someone else than the gateway
    if (error instanceof SyntaxError) throw new ApiRequestError(0)

    throw new ApiRequestError()
  }

  if (!result.response.ok) throw new ApiRequestError(result.response.status, result.error)

  return result.data as TData
}

let refreshing: Promise<boolean> | undefined

/**
 * Refreshes the session once, however many requests found the access token expired at the same time: a refresh token
 * works only once, and a second use would end the session.
 */
export const refreshSession = (): Promise<boolean> => {
  refreshing ??= send(() => api.POST('/auth/refresh'))
    .then(() => true)
    .catch(() => false)
    .finally(() => {
      refreshing = undefined
    })

  return refreshing
}

/**
 * Makes a call of the API client (`() => api.GET('/me')`) and resolves with its data, or rejects with an
 * ApiRequestError. A call refused for want of a valid access token is made again once the session is refreshed, if
 * it can be.
 */
export const request = async <TData>(call: Call<TData>): Promise<TData> => {
  try {
    return await send(call)
  } catch (error) {
    if (!isUnauthenticated(error) || !(await refreshSession())) throw error

    return send(call)
  }
}
