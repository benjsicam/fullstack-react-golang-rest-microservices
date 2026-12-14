import { describe, expect, it } from 'vitest'

import { ApiRequestError, ERROR_CODES, ERROR_MESSAGES, errorMessage, hasErrorCode, isUnauthenticated } from './errors'

const error = (code: string, message: string | string[] = 'Gateway message', extra: Record<string, unknown> = {}, status = 400) =>
  new ApiRequestError(status, { statusCode: status, code, message, ...extra })

describe('API errors', () => {
  it('takes the status, code and message of the error body', () => {
    const failure = error(ERROR_CODES.NOT_FOUND, 'Record not found.', {}, 404)

    expect(failure).toMatchObject({ status: 404, code: ERROR_CODES.NOT_FOUND, message: 'Record not found.', name: 'ApiRequestError' })
  })

  it('joins the messages of the invalid fields', () => {
    expect(error(ERROR_CODES.BAD_REQUEST, ['title should not be empty', 'body must be a string']).message).toBe('title should not be empty body must be a string')
  })

  it('stands for a network failure when there is no status, and ignores a body that is not an error', () => {
    expect(new ApiRequestError()).toMatchObject({ status: undefined, code: undefined, message: ERROR_MESSAGES.UNEXPECTED })
    expect(new ApiRequestError(502, '<h1>Bad gateway</h1>')).toMatchObject({ status: 502, body: undefined, requestId: undefined })
  })

  it('tells codes apart', () => {
    expect(hasErrorCode(error(ERROR_CODES.CONFLICT), ERROR_CODES.CONFLICT)).toBe(true)
    expect(hasErrorCode(new Error('other'), ERROR_CODES.CONFLICT)).toBe(false)
    expect(isUnauthenticated(error(ERROR_CODES.UNAUTHENTICATED))).toBe(true)
    expect(isUnauthenticated(error(ERROR_CODES.FORBIDDEN))).toBe(false)
  })

  describe('errorMessage', () => {
    it.each([ERROR_CODES.BAD_USER_INPUT, ERROR_CODES.CONFLICT, ERROR_CODES.FORBIDDEN, ERROR_CODES.NOT_FOUND, ERROR_CODES.TOO_MANY_REQUESTS])('shows the message of %s as it is', (code) => {
      expect(errorMessage(error(code, 'Email taken'))).toBe('Email taken')
    })

    it('quotes the request id of an unexpected error', () => {
      expect(errorMessage(error(ERROR_CODES.INTERNAL_SERVER_ERROR, 'Unexpected error.', { requestId: 'req-1' }, 500))).toBe(ERROR_MESSAGES.UNEXPECTED_WITH_ID('req-1'))
    })

    it('replaces other messages', () => {
      expect(errorMessage(error(ERROR_CODES.UNAUTHENTICATED, 'Unauthorized', {}, 401))).toBe(ERROR_MESSAGES.UNEXPECTED)
      expect(errorMessage(new ApiRequestError(502))).toBe(ERROR_MESSAGES.UNEXPECTED)
    })

    it('blames the network when the gateway could not be reached, or for anything else', () => {
      expect(errorMessage(new ApiRequestError())).toBe(ERROR_MESSAGES.NETWORK)
      expect(errorMessage(new TypeError('Failed to fetch'))).toBe(ERROR_MESSAGES.NETWORK)
    })
  })
})
