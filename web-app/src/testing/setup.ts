import '@testing-library/jest-dom/vitest'

import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

// Event streams go to an in-memory fake, which tests publish events to (see fake-events.ts)
vi.mock('../api/events', async () => ({ ...(await vi.importActual<object>('../api/events')), ...(await import('./fake-events')) }))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})
