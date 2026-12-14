import type { OrderBy, Schemas } from './schema'

/** The gateway takes `where` and `orderBy` as JSON in the query string. */
export const jsonParam = (value: object): string => JSON.stringify(value)

export const NEWEST_FIRST = jsonParam([{ createdAt: 'desc' }] satisfies OrderBy)

export const OLDEST_FIRST = jsonParam([{ createdAt: 'asc' }] satisfies OrderBy)

export const PUBLISHED_ONLY = jsonParam({ published: { equals: true } } satisfies Schemas['PostWhereInput'])
