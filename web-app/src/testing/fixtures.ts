import type { PublicUser, Viewer } from '../api/schema'
import type { CommentItem } from '../comments/comments.api'
import type { PostSummary } from '../posts/posts.api'

export const CREATED_AT = '2026-12-01T09:30:00.000Z'

export const viewer: Viewer = { id: 'user-1', name: 'Jane Writer', email: 'jane@example.com', age: 30, createdAt: CREATED_AT, updatedAt: CREATED_AT, version: 1 }

export const otherUser: PublicUser = { id: 'user-2', name: 'Rafa Reader', age: null, createdAt: CREATED_AT, updatedAt: CREATED_AT, version: 1 }

const authorOf = ({ id, name, age, createdAt, updatedAt, version }: PublicUser): PublicUser => ({ id, name, age, createdAt, updatedAt, version })

/** An author: who it is, and the rest as any user's. */
type AuthorOverride = Pick<PublicUser, 'id' | 'name'> & Partial<PublicUser>

type Overrides<TRecord> = Partial<Omit<TRecord, 'author'>> & { author?: AuthorOverride }

export const post = (id: string, overrides: Overrides<PostSummary> = {}): PostSummary => {
  const author = { ...authorOf(viewer), ...overrides.author }

  return {
    id,
    title: `Post ${id}`,
    body: `The body of post ${id}.`,
    published: true,
    createdAt: CREATED_AT,
    updatedAt: CREATED_AT,
    version: 1,
    ...overrides,
    author,
    authorId: author.id
  }
}

export const comment = (id: string, overrides: Overrides<CommentItem> = {}): CommentItem => {
  const author = { ...authorOf(otherUser), ...overrides.author }

  return {
    id,
    text: `Comment ${id}`,
    postId: 'p1',
    createdAt: CREATED_AT,
    updatedAt: CREATED_AT,
    version: 1,
    ...overrides,
    author,
    authorId: author.id
  }
}

/** A page of a list, as the gateway answers it. */
export const page = <TNode>(nodes: TNode[], hasNextPage = false, endCursor = 'cursor') => ({
  data: nodes,
  pageInfo: { startCursor: 'start', endCursor, hasNextPage, hasPreviousPage: false }
})
