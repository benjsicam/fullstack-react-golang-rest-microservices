import { API_PATH } from './api.constants'

/**
 * The gateway's event streams (server-sent events) and the events they send, each with the record it carries as JSON.
 * EventSource reconnects by itself when the connection drops, after the delay the gateway asks for.
 */
export const EVENTS = {
  POST_ADDED: 'post-added',
  COMMENT_ADDED: 'comment-added'
} as const

export type EventName = (typeof EVENTS)[keyof typeof EVENTS]

/**
 * Listens to the events of a stream of the API (a path such as `/posts/events?expand=author`), calling onData with
 * each event's record. Returns the function that stops listening.
 */
export const subscribe = <TData>(path: string, event: EventName, onData: (data: TData) => void): (() => void) => {
  // Same-origin: the auth cookies go along, as with every request of the app
  const source = new EventSource(`${API_PATH}${path}`)

  source.addEventListener(event, (message: MessageEvent<string>) => {
    let data: TData

    try {
      data = JSON.parse(message.data) as TData
    } catch {
      // A stream is a live view of data the page has already loaded: an event it cannot read is not worth an error
      return
    }

    onData(data)
  })

  return () => source.close()
}
