import { useEffect, useEffectEvent } from 'react'

import { subscribe, type EventName } from './events'

/** Listens to an event stream while the component is mounted (and `enabled`), and again whenever the path changes. */
export const useEventStream = <TData>(path: string, event: EventName, onData: (data: TData) => void, enabled = true): void => {
  const handleData = useEffectEvent(onData)

  useEffect(() => {
    if (!enabled) return undefined

    return subscribe<TData>(path, event, handleData)
  }, [path, event, enabled])
}
