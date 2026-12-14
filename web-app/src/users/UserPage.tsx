import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router'

import { ERROR_CODES, hasErrorCode } from '../api/errors'
import { allNodes } from '../api/pages'
import { PostList } from '../posts/PostList'
import { DateTime } from '../ui/DateTime'
import { ErrorMessage, Loading } from '../ui/Feedback'
import { LoadMore } from '../ui/LoadMore'
import { useDocumentTitle } from '../ui/use-document-title'
import { userPostsQuery, userQuery } from './users.queries'

/** A user's page: who they are and what they have published. */
export const UserPage = () => {
  const { id = '' } = useParams()
  const profile = useQuery(userQuery(id))
  const posts = useInfiniteQuery(userPostsQuery(id))
  const user = profile.data

  useDocumentTitle(user?.name)

  if (profile.isPending) return <Loading />

  if (!user) {
    return hasErrorCode(profile.error, ERROR_CODES.NOT_FOUND) ? (
      <section className="empty">
        <h1 className="page-title">User not found</h1>
        <p>The account may have been deleted.</p>
      </section>
    ) : (
      <ErrorMessage error={profile.error} />
    )
  }

  return (
    <section>
      <header className="page-header page-header--stacked">
        <h1 className="page-title">{user.name}</h1>
        <p className="byline">
          Writing here since <DateTime value={user.createdAt} />
        </p>
      </header>
      {posts.isPending ? (
        <Loading label="Loading posts…" />
      ) : !posts.data ? (
        <ErrorMessage error={posts.error} />
      ) : (
        <>
          <PostList posts={allNodes(posts.data)} showAuthor={false} empty={<p>{user.name} hasn't published anything yet.</p>} />
          <LoadMore
            label="Show older posts"
            hasNextPage={posts.hasNextPage}
            isFetchingNextPage={posts.isFetchingNextPage}
            fetchNextPage={posts.fetchNextPage}
            error={posts.isFetchNextPageError ? posts.error : null}
          />
        </>
      )}
    </section>
  )
}
