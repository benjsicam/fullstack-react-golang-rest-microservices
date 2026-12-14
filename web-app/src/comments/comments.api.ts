import { api, request } from '../api/client'
import type { Page } from '../api/pages'
import { jsonParam, OLDEST_FIRST } from '../api/query-params'
import type { Schemas, WithAuthor } from '../api/schema'

/** A comment as the app shows it: with its author, which it always asks for. */
export type CommentItem = WithAuthor<Schemas['Comment']>

/** How many comments a page of a post's comments loads. */
export const COMMENTS_PAGE_SIZE = 20

/** The related records the app asks for with each comment. */
export const COMMENT_EXPAND: Schemas['CommentExpand'][] = ['author']

/** The stream of a post's comments as they are added. */
export const commentEventsPath = (post: string): string => `/posts/${encodeURIComponent(post)}/comments/events?expand=${COMMENT_EXPAND.join(',')}`

/** A post's comments, oldest first. */
export const fetchPostComments = async (post: string, after?: string): Promise<Page<CommentItem>> =>
  (await request(() =>
    api.GET('/posts/{id}/comments', { params: { path: { id: post }, query: { first: COMMENTS_PAGE_SIZE, after, orderBy: OLDEST_FIRST, expand: COMMENT_EXPAND } } })
  )) as Page<CommentItem>

export const fetchCommentCount = async (post: string): Promise<number> =>
  (await request(() => api.GET('/comments/count', { params: { query: { where: jsonParam({ postId: { equals: post } } satisfies Schemas['CommentWhereInput']) } } }))).count

export const createComment = async (body: Schemas['CreateCommentInput']): Promise<CommentItem> =>
  (await request(() => api.POST('/comments', { params: { query: { expand: COMMENT_EXPAND } }, body }))) as CommentItem

export const updateComment = async (id: string, body: Schemas['UpdateCommentInput']): Promise<CommentItem> =>
  (await request(() => api.PATCH('/comments/{id}', { params: { path: { id }, query: { expand: COMMENT_EXPAND } }, body }))) as CommentItem

export const deleteComment = (id: string): Promise<void> => request(() => api.DELETE('/comments/{id}', { params: { path: { id } } }))
