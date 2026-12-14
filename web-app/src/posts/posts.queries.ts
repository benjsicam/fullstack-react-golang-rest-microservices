import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { nextCursor } from '../api/pages'
import { fetchFeed, fetchMyPosts, fetchPost } from './posts.api'

export { POSTS_PAGE_SIZE, type PostSummary } from './posts.api'

export const POSTS_QUERY_KEYS = {
  all: ['posts'] as const,
  feed: (q: string) => [...POSTS_QUERY_KEYS.all, 'feed', q] as const,
  mine: () => [...POSTS_QUERY_KEYS.all, 'mine'] as const,
  detail: (id: string) => [...POSTS_QUERY_KEYS.all, 'detail', id] as const
}

export const feedQuery = (q: string) =>
  infiniteQueryOptions({
    queryKey: POSTS_QUERY_KEYS.feed(q),
    queryFn: ({ pageParam }) => fetchFeed(q, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: nextCursor
  })

export const myPostsQuery = () =>
  infiniteQueryOptions({
    queryKey: POSTS_QUERY_KEYS.mine(),
    queryFn: ({ pageParam }) => fetchMyPosts(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: nextCursor
  })

export const postQuery = (id: string) =>
  queryOptions({
    queryKey: POSTS_QUERY_KEYS.detail(id),
    queryFn: () => fetchPost(id)
  })
