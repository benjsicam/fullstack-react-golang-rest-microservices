import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { nextCursor } from '../api/pages'
import { fetchUserPosts } from '../posts/posts.api'
import { fetchUser } from './users.api'

export const USERS_QUERY_KEYS = {
  profile: (id: string) => ['users', id] as const,
  posts: (id: string) => [...USERS_QUERY_KEYS.profile(id), 'posts'] as const
}

export const userQuery = (id: string) =>
  queryOptions({
    queryKey: USERS_QUERY_KEYS.profile(id),
    queryFn: () => fetchUser(id)
  })

/** A user's published posts, newest first. */
export const userPostsQuery = (id: string) =>
  infiniteQueryOptions({
    queryKey: USERS_QUERY_KEYS.posts(id),
    queryFn: ({ pageParam }) => fetchUserPosts(id, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: nextCursor
  })
