import { afterEach, describe, expect, it, vi } from 'vitest'

// setup.ts replaces the module with a fake for the other tests
const { EVENTS, subscribe } = await vi.importActual<typeof import('./events')>('./events')

/** Stands in for the browser's EventSource, which jsdom does not have. */
class FakeEventSource extends EventTarget {
  static instances: FakeEventSource[] = []

  closed = false

  constructor(readonly url: string) {
    super()
    FakeEventSource.instances.push(this)
  }

  close() {
    this.closed = true
  }

  emit(type: string, data: string) {
    this.dispatchEvent(new MessageEvent(type, { data }))
  }
}

describe('event streams', () => {
  afterEach(() => {
    FakeEventSource.instances = []
  })

  it('listens to a stream of the API on the page origin, passes on the record of each event, and closes', () => {
    vi.stubGlobal('EventSource', FakeEventSource)
    const onData = vi.fn()

    const unsubscribe = subscribe('/posts/events?expand=author', EVENTS.POST_ADDED, onData)
    const [source] = FakeEventSource.instances

    expect(source.url).toBe('/api/posts/events?expand=author')

    source.emit(EVENTS.POST_ADDED, '{"id":"post-1"}')
    source.emit(EVENTS.COMMENT_ADDED, '{"id":"comment-1"}')
    source.emit(EVENTS.POST_ADDED, 'not JSON')

    expect(onData).toHaveBeenCalledTimes(1)
    expect(onData).toHaveBeenCalledWith({ id: 'post-1' })

    unsubscribe()
    expect(source.closed).toBe(true)
  })
})
