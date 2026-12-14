import { act, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { ERROR_CODES } from '../api/errors'
import { EVENTS } from '../api/events'
import { publish } from '../testing/fake-events'
import { page, otherUser, post, viewer } from '../testing/fixtures'
import { created, failure, mockApi, noContent, ok } from '../testing/api'
import { renderApp } from '../testing/render'
import { EXCERPT_LENGTH, excerpt } from './excerpt'

/** The query of a page of the feed */
const feedPage = { first: 10, where: { published: { equals: true } }, orderBy: [{ createdAt: 'desc' }], expand: 'author' }

const signedIn = { getProfile: () => ok(viewer) }
const noComments = { getPostComments: () => ok(page([])), getCommentCount: () => ok({ count: 0 }) }

describe('posts', () => {
  describe('feed', () => {
    it('lists the published posts, and loads older ones', async () => {
      const { callsOf } = mockApi({
        getPosts: ({ after }) => (after ? ok(page([post('p3')])) : ok(page([post('p1'), post('p2', { author: otherUser })], true, 'after-p2')))
      })
      const { user } = renderApp('/')

      expect(await screen.findByRole('link', { name: 'Post p1' })).toHaveAttribute('href', '/posts/p1')
      expect(screen.getByRole('link', { name: otherUser.name })).toHaveAttribute('href', `/users/${otherUser.id}`)

      await user.click(screen.getByRole('button', { name: 'Show older posts' }))

      expect(await screen.findByRole('link', { name: 'Post p3' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Show older posts' })).not.toBeInTheDocument()
      expect(callsOf('getPosts')).toEqual([feedPage, { ...feedPage, after: 'after-p2' }])
    })

    it('searches post titles', async () => {
      const { callsOf } = mockApi({ getPosts: ({ q }) => ok(page(q ? [] : [post('p1')])) })
      const { user, router } = renderApp('/')

      await screen.findByRole('link', { name: 'Post p1' })
      await user.type(screen.getByRole('searchbox', { name: 'Search post titles' }), '  openapi ')
      await user.click(screen.getByRole('button', { name: 'Search' }))

      expect(await screen.findByText('No post title mentions “openapi”.')).toBeInTheDocument()
      expect(screen.getByRole('heading', { name: 'Posts about “openapi”' })).toBeInTheDocument()
      expect(router.state.location.search).toBe('?q=openapi')
      expect(callsOf('getPosts').at(-1)).toEqual({ ...feedPage, q: 'openapi' })

      await user.clear(screen.getByRole('searchbox', { name: 'Search post titles' }))
      await user.click(screen.getByRole('button', { name: 'Search' }))

      await screen.findByRole('heading', { name: 'Latest posts' })
      expect(router.state.location.search).toBe('')
    })

    it('invites the first post', async () => {
      mockApi({ getPosts: () => ok(page([])) })
      renderApp('/')

      expect(await screen.findByRole('link', { name: 'Sign up to write the first post' })).toBeInTheDocument()
    })

    it('invites a signed-in user to write the first post', async () => {
      mockApi({ ...signedIn, getPosts: () => ok(page([])) })
      renderApp('/')

      expect(await screen.findByRole('link', { name: 'Write the first post' })).toHaveAttribute('href', '/posts/new')
    })

    it('shows why the posts did not load', async () => {
      mockApi({ getPosts: () => failure(ERROR_CODES.BAD_USER_INPUT, 'first and last must be between 1 and 100.') })
      renderApp('/')

      expect(await screen.findByRole('alert')).toHaveTextContent('first and last must be between 1 and 100.')
    })

    it('adds new published posts as they arrive, marked', async () => {
      mockApi({ getPosts: () => ok(page([post('p1')])) })
      renderApp('/')

      await screen.findByRole('link', { name: 'Post p1' })
      act(() => publish(EVENTS.POST_ADDED, post('draft', { published: false })))
      act(() => publish(EVENTS.POST_ADDED, post('p2')))
      act(() => publish(EVENTS.POST_ADDED, post('p2')))

      const items = screen.getAllByRole('listitem')

      expect(items).toHaveLength(2)
      expect(items[0]).toHaveTextContent('Post p2')
      expect(items[0]).toHaveClass('is-fresh')
      expect(items[1]).not.toHaveClass('is-fresh')
    })

    it('shortens long posts', () => {
      expect(excerpt('Short\n\n post.')).toBe('Short post.')
      expect(excerpt('word '.repeat(100))).toHaveLength(EXCERPT_LENGTH)
      expect(excerpt('ab😀cd', 3)).toBe('ab😀…')
    })
  })

  describe('post page', () => {
    it('shows a post', async () => {
      mockApi({ ...noComments, getPost: () => ok(post('p1', { author: otherUser, body: 'One.\n\nTwo.', updatedAt: '2026-12-02T09:30:00.000Z', published: false })) })
      renderApp('/posts/p1')

      expect(await screen.findByRole('heading', { level: 1, name: 'Post p1' })).toBeInTheDocument()
      expect(screen.getByText('One.')).toBeInTheDocument()
      expect(screen.getByText('Two.')).toBeInTheDocument()
      expect(screen.getByText(/edited/)).toBeInTheDocument()
      expect(screen.getByText('Draft')).toBeInTheDocument()
      expect(screen.queryByRole('link', { name: 'Edit' })).not.toBeInTheDocument()
      await waitFor(() => expect(document.title).toBe('Post p1 | REST Blog'))
    })

    it('says when the post does not exist', async () => {
      mockApi({ ...noComments, getPost: () => failure(ERROR_CODES.NOT_FOUND, 'Record not found.') })
      renderApp('/posts/gone')

      expect(await screen.findByRole('heading', { name: 'Post not found' })).toBeInTheDocument()
    })

    it('shows other errors', async () => {
      mockApi({ ...noComments, getPost: () => failure(ERROR_CODES.BAD_USER_INPUT, 'Invalid id.') })
      renderApp('/posts/bad')

      expect(await screen.findByRole('alert')).toHaveTextContent('Invalid id.')
    })

    it('lets the author delete it, after confirming', async () => {
      const { callsOf } = mockApi({
        ...signedIn,
        ...noComments,
        getPost: () => ok(post('p1')),
        deletePost: () => noContent(),
        getMyPosts: () => ok(page([]))
      })
      const { user, router } = renderApp('/posts/p1')

      await user.click(await screen.findByRole('button', { name: 'Delete' }))
      await user.click(screen.getByRole('button', { name: 'Keep it' }))
      await user.click(screen.getByRole('button', { name: 'Delete' }))
      await user.click(screen.getByRole('button', { name: 'Delete post' }))

      await screen.findByRole('heading', { name: 'Your posts' })
      expect(router.state.location.pathname).toBe('/my-posts')
      expect(callsOf('deletePost')).toEqual([{ id: 'p1' }])
    })
  })

  describe('editor', () => {
    it('publishes a new post and shows it', async () => {
      const { callsOf } = mockApi({ ...signedIn, ...noComments, createPost: ({ body }) => created(post('p9', body)) })
      const { user, router } = renderApp('/posts/new')

      await user.type(await screen.findByLabelText('Title'), 'Hello')
      await user.type(screen.getByLabelText('Text'), 'World')
      await user.click(screen.getByRole('button', { name: 'Publish' }))

      expect(await screen.findByRole('heading', { level: 1, name: 'Hello' })).toBeInTheDocument()
      expect(router.state.location.pathname).toBe('/posts/p9')
      expect(callsOf('createPost')).toEqual([{ expand: 'author', body: { title: 'Hello', body: 'World', published: true } }])
      expect(callsOf('getPost')).toEqual([])
    })

    it('saves a new post as a draft', async () => {
      const { callsOf } = mockApi({ ...signedIn, ...noComments, createPost: ({ body }) => created(post('p9', body)) })
      const { user } = renderApp('/posts/new')

      await user.type(await screen.findByLabelText('Title'), 'Hello')
      await user.type(screen.getByLabelText('Text'), 'World')
      await user.click(screen.getByRole('button', { name: 'Save as draft' }))

      await screen.findByText('Draft')
      expect(callsOf('createPost')[0].body.published).toBe(false)
    })

    it('shows why a post was not saved', async () => {
      mockApi({ ...signedIn, createPost: () => failure(ERROR_CODES.BAD_USER_INPUT, 'title should not be empty') })
      const { user, router } = renderApp('/posts/new')

      await user.type(await screen.findByLabelText('Title'), 'Hello')
      await user.type(screen.getByLabelText('Text'), 'World')
      await user.click(screen.getByRole('button', { name: 'Publish' }))

      expect(await screen.findByRole('alert')).toHaveTextContent('title should not be empty')
      expect(router.state.location.pathname).toBe('/posts/new')
    })

    it('edits a post of the signed-in user', async () => {
      const { callsOf } = mockApi({ ...signedIn, ...noComments, getPost: () => ok(post('p1')), updatePost: ({ id, body }) => ok(post(id, body)) })
      const { user } = renderApp('/posts/p1')

      await user.click(await screen.findByRole('link', { name: 'Edit' }))
      const title = await screen.findByLabelText('Title')

      expect(title).toHaveValue('Post p1')
      await user.clear(title)
      await user.type(title, 'Renamed')
      await user.click(screen.getByRole('button', { name: 'Save changes' }))

      expect(await screen.findByRole('heading', { level: 1, name: 'Renamed' })).toBeInTheDocument()
      expect(callsOf('updatePost')).toEqual([{ id: 'p1', expand: 'author', body: { title: 'Renamed', body: 'The body of post p1.', published: true } }])
    })

    it('offers to publish a draft, or unpublish a published post', async () => {
      mockApi({ ...signedIn, getPost: ({ id }) => ok(post(id, { published: id === 'p1' })) })
      renderApp('/posts/p2/edit')

      expect(await screen.findByRole('button', { name: 'Publish' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Save as draft' })).toBeInTheDocument()
    })

    it('shows the edit page of a published post with its options', async () => {
      mockApi({ ...signedIn, getPost: () => ok(post('p1')) })
      renderApp('/posts/p1/edit')

      expect(await screen.findByRole('button', { name: 'Unpublish and save as draft' })).toBeInTheDocument()
      await waitFor(() => expect(document.title).toBe('Edit “Post p1” | REST Blog'))
    })

    it('sends anyone else back to the post', async () => {
      mockApi({ ...signedIn, ...noComments, getPost: () => ok(post('p1', { author: otherUser })) })
      const { router } = renderApp('/posts/p1/edit')

      await screen.findByRole('heading', { level: 1, name: 'Post p1' })
      expect(router.state.location.pathname).toBe('/posts/p1')
    })

    it('shows why the post could not be loaded for editing', async () => {
      mockApi({ ...signedIn, getPost: () => failure(ERROR_CODES.NOT_FOUND, 'Record not found.') })
      renderApp('/posts/gone/edit')

      expect(await screen.findByRole('alert')).toHaveTextContent('Record not found.')
    })
  })

  describe('my posts', () => {
    it('lists the signed-in user’s posts, drafts included', async () => {
      mockApi({ ...signedIn, getMyPosts: ({ after }) => ok(after ? page([post('p2')]) : page([post('p1', { published: false })], true)) })
      const { user } = renderApp('/my-posts')

      expect(await screen.findByRole('link', { name: 'Post p1' })).toBeInTheDocument()
      expect(within(screen.getByRole('list')).getByText('Draft')).toBeInTheDocument()
      expect(within(screen.getByRole('list')).queryByRole('link', { name: viewer.name })).not.toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: 'Show older posts' }))
      expect(await screen.findByRole('link', { name: 'Post p2' })).toBeInTheDocument()
    })

    it('says when there are none', async () => {
      mockApi({ ...signedIn, getMyPosts: () => ok(page([])) })
      renderApp('/my-posts')

      expect(await screen.findByText(/You haven't written anything yet/)).toBeInTheDocument()
    })

    it('shows why they did not load', async () => {
      mockApi({ ...signedIn, getMyPosts: () => failure(ERROR_CODES.FORBIDDEN, 'Forbidden') })
      renderApp('/my-posts')

      expect(await screen.findByRole('alert')).toHaveTextContent('Forbidden')
    })
  })
})
