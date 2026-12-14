import type { EventName } from '../api/events'

interface OpenStream {
  path: string
  event: EventName
  onData: (data: unknown) => void
}

const open = new Set<OpenStream>()

/** Stands in for api/events.ts: keeps the event streams open in memory. */
export const subscribe = <TData>(path: string, event: EventName, onData: (data: TData) => void): (() => void) => {
  const stream: OpenStream = { path, event, onData: onData as (data: unknown) => void }

  open.add(stream)

  return () => open.delete(stream)
}

/** Sends an event to the open streams that listen to it, as the gateway would; to those of one path if given. */
export const publish = (event: EventName, data: unknown, path?: string): void => {
  for (const stream of open) if (stream.event === event && (path === undefined || stream.path === path)) stream.onData(data)
}

/** The paths of the open streams that listen to an event. */
export const openStreams = (event: EventName): string[] => [...open].filter((stream) => stream.event === event).map(({ path }) => path)
