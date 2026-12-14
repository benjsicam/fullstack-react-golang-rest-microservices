import { api, request } from '../api/client'
import type { Page } from '../api/pages'
import { NEWEST_FIRST, PUBLISHED_ONLY } from '../api/query-params'
import type { Schemas, WithAuthor } from '../api/schema'

/** A post as the app shows it: with its author, which it always asks for. */
export type PostSummary = WithAuthor<Schemas['Post']>

/** How many posts a page of a list loads. */
export const POSTS_PAGE_SIZE = 10

/** The related records the app asks for with each post. */
export const POST_EXPAND: Schemas['PostExpand'][] = ['author']

/** The stream of the posts as they are added, drafts included. */
export const POST_EVENTS_PATH = `/posts/events?expand=${POST_EXPAND.join(',')}`

const asPage = (page: Schemas['PostsPage']): Page<PostSummary> => page as Page<PostSummary>

/** The published posts, newest first, with an optional search of their titles. */
export const fetchFeed = async (q: string, after?: string): Promise<Page<PostSummary>> =>
  asPage(await request(() => api.GET('/posts', { params: { query: { first: POSTS_PAGE_SIZE, after, q: q || undefined, where: PUBLISHED_ONLY, orderBy: NEWEST_FIRST, expand: POST_EXPAND } } })))

/** The signed-in user's posts, drafts included, newest first. */
export const fetchMyPosts = async (after?: string): Promise<Page<PostSummary>> =>
  asPage(await request(() => api.GET('/me/posts', { params: { query: { first: POSTS_PAGE_SIZE, after, orderBy: NEWEST_FIRST, expand: POST_EXPAND } } })))

/** A user's published posts, newest first. */
export const fetchUserPosts = async (id: string, after?: string): Promise<Page<PostSummary>> =>
  asPage(await request(() => api.GET('/users/{id}/posts', { params: { path: { id }, query: { first: POSTS_PAGE_SIZE, after, where: PUBLISHED_ONLY, orderBy: NEWEST_FIRST, expand: POST_EXPAND } } })))

export const fetchPost = async (id: string): Promise<PostSummary> => (await request(() => api.GET('/posts/{id}', { params: { path: { id }, query: { expand: POST_EXPAND } } }))) as PostSummary

export const createPost = async (body: Schemas['CreatePostInput']): Promise<PostSummary> =>
  (await request(() => api.POST('/posts', { params: { query: { expand: POST_EXPAND } }, body }))) as PostSummary

export const updatePost = async (id: string, body: Schemas['UpdatePostInput']): Promise<PostSummary> =>
  (await request(() => api.PATCH('/posts/{id}', { params: { path: { id }, query: { expand: POST_EXPAND } }, body }))) as PostSummary

export const deletePost = (id: string): Promise<void> => request(() => api.DELETE('/posts/{id}', { params: { path: { id } } }))
