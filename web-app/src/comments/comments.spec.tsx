import { act, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { ERROR_CODES } from '../api/errors'
import { EVENTS } from '../api/events'
import { openStreams, publish } from '../testing/fake-events'
import { comment, page, post, viewer } from '../testing/fixtures'
import { created, failure, mockApi, noContent, ok } from '../testing/api'
import { renderApp } from '../testing/render'

const signedIn = { getProfile: () => ok(viewer) }
const ownComment = comment('c2', { author: { id: viewer.id, name: viewer.name } })

const onPost = (comments: ReturnType<typeof comment>[], count = comments.length) => ({
  getPost: () => ok(post('p1', { author: { id: 'user-3', name: 'Ola Author' } })),
  getPostComments: () => ok(page(comments)),
  getCommentCount: () => ok({ count })
})

const commentList = () => screen.getByRole('list')

describe('comments', () => {
  it('lists a post’s comments and loads more', async () => {
    const { callsOf } = mockApi({
      ...onPost([], 2),
      getPostComments: ({ after }) => ok(after ? page([comment('c2')]) : page([comment('c1')], true, 'after-c1'))
    })
    const { user } = renderApp('/posts/p1')

    expect(await screen.findByRole('heading', { name: '2 comments' })).toBeInTheDocument()
    expect(await screen.findByText('Comment c1')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Show more comments' }))
    expect(await screen.findByText('Comment c2')).toBeInTheDocument()
    expect(callsOf('getPostComments')).toEqual([
      { id: 'p1', first: 20, orderBy: [{ createdAt: 'asc' }], expand: 'author' },
      { id: 'p1', first: 20, orderBy: [{ createdAt: 'asc' }], expand: 'author', after: 'after-c1' }
    ])
  })

  it('counts one comment', async () => {
    mockApi(onPost([comment('c1')]))
    renderApp('/posts/p1')

    expect(await screen.findByRole('heading', { name: '1 comment' })).toBeInTheDocument()
  })

  it('asks a signed-out reader to log in to comment, then brings them back', async () => {
    mockApi({ ...onPost([]), login: () => ok(viewer) })
    const { user, router } = renderApp('/posts/p1')

    const prompt = (await screen.findByText(/to join the discussion/)).closest('p') as HTMLElement

    await user.click(within(prompt).getByRole('link', { name: 'Log in' }))
    await user.type(await screen.findByLabelText('Email'), viewer.email)
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Log in' }))

    expect(await screen.findByLabelText('Add a comment')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/posts/p1')
  })

  it('shows why the comments did not load', async () => {
    mockApi({ ...onPost([]), getPostComments: () => failure(ERROR_CODES.BAD_USER_INPUT, 'Invalid cursor.') })
    renderApp('/posts/p1')

    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid cursor.')
  })

  it('adds a comment', async () => {
    let count = 0
    const { callsOf } = mockApi({
      ...signedIn,
      ...onPost([]),
      getCommentCount: () => ok({ count }),
      createComment: ({ body }) => {
        count = 1
        return created({ ...ownComment, text: body.text })
      }
    })
    const { user } = renderApp('/posts/p1')

    await user.type(await screen.findByLabelText('Add a comment'), 'Nice post')
    await user.click(screen.getByRole('button', { name: 'Post comment' }))

    expect(await within(await screen.findByRole('list')).findByText('Nice post')).toBeInTheDocument()
    expect(screen.getByLabelText('Add a comment')).toHaveValue('')
    expect(await screen.findByRole('heading', { name: '1 comment' })).toBeInTheDocument()
    expect(callsOf('createComment')).toEqual([{ expand: 'author', body: { postId: 'p1', text: 'Nice post' } }])
  })

  it('shows why a comment was not added', async () => {
    mockApi({ ...signedIn, ...onPost([]), createComment: () => failure(ERROR_CODES.NOT_FOUND, 'Record not found.') })
    const { user } = renderApp('/posts/p1')

    await user.type(await screen.findByLabelText('Add a comment'), 'Nice post')
    await user.click(screen.getByRole('button', { name: 'Post comment' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Record not found.')
  })

  it('adds the comments others post as they arrive, marked', async () => {
    mockApi({ ...signedIn, ...onPost([comment('c1')]) })
    renderApp('/posts/p1')

    await screen.findByText('Comment c1')
    expect(openStreams(EVENTS.COMMENT_ADDED)).toEqual(['/posts/p1/comments/events?expand=author'])

    act(() => publish(EVENTS.COMMENT_ADDED, comment('c3')))
    act(() => publish(EVENTS.COMMENT_ADDED, ownComment))

    expect((await screen.findByText('Comment c3')).closest('li')).toHaveClass('is-fresh')
    expect((await screen.findByText('Comment c2')).closest('li')).not.toHaveClass('is-fresh')
    expect(within(commentList()).getAllByRole('listitem')).toHaveLength(3)
  })

  it('lets the author edit their comment', async () => {
    const { callsOf } = mockApi({
      ...signedIn,
      ...onPost([comment('c1'), ownComment]),
      updateComment: ({ id, body }) => ok({ ...ownComment, id, text: body.text, updatedAt: '2026-12-02T00:00:00.000Z' })
    })
    const { user } = renderApp('/posts/p1')

    await screen.findByText('Comment c2')
    expect(screen.getAllByRole('button', { name: 'Edit' })).toHaveLength(1)

    await user.click(screen.getByRole('button', { name: 'Edit' }))
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await user.click(screen.getByRole('button', { name: 'Edit' }))
    const field = screen.getByLabelText('Edit your comment')

    await user.clear(field)
    await user.type(field, 'Better words')
    await user.click(screen.getByRole('button', { name: 'Save comment' }))

    expect(await screen.findByText('Better words')).toBeInTheDocument()
    expect(screen.getByText(/\(edited\)/)).toBeInTheDocument()
    expect(screen.getByText('Comment c1')).toBeInTheDocument()
    expect(callsOf('updateComment')).toEqual([{ id: 'c2', expand: 'author', body: { text: 'Better words' } }])
  })

  it('lets the author delete their comment, after confirming', async () => {
    const { callsOf } = mockApi({ ...signedIn, ...onPost([comment('c1'), ownComment]), deleteComment: () => noContent() })
    const { user } = renderApp('/posts/p1')

    await user.click(await screen.findByRole('button', { name: 'Delete' }))
    await user.click(screen.getByRole('button', { name: 'Keep it' }))
    await user.click(screen.getByRole('button', { name: 'Delete' }))
    await user.click(screen.getByRole('button', { name: 'Delete comment' }))

    await waitFor(() => expect(screen.queryByText('Comment c2')).not.toBeInTheDocument())
    expect(screen.getByText('Comment c1')).toBeInTheDocument()
    expect(callsOf('deleteComment')).toEqual([{ id: 'c2' }])
  })
})
