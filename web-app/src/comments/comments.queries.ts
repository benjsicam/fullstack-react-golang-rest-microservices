import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { nextCursor } from '../api/pages'
import { fetchCommentCount, fetchPostComments } from './comments.api'

export { COMMENTS_PAGE_SIZE, type CommentItem } from './comments.api'

export const COMMENTS_QUERY_KEYS = {
  ofPost: (post: string) => ['comments', post] as const,
  list: (post: string) => [...COMMENTS_QUERY_KEYS.ofPost(post), 'list'] as const,
  count: (post: string) => [...COMMENTS_QUERY_KEYS.ofPost(post), 'count'] as const
}

export const postCommentsQuery = (post: string) =>
  infiniteQueryOptions({
    queryKey: COMMENTS_QUERY_KEYS.list(post),
    queryFn: ({ pageParam }) => fetchPostComments(post, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: nextCursor
  })

export const commentCountQuery = (post: string) =>
  queryOptions({
    queryKey: COMMENTS_QUERY_KEYS.count(post),
    queryFn: () => fetchCommentCount(post)
  })
