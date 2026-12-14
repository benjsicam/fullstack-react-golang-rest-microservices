import { screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { ERROR_CODES } from '../api/errors'
import { page, otherUser, post, viewer } from '../testing/fixtures'
import { failure, mockApi, ok } from '../testing/api'
import { renderApp } from '../testing/render'

const signedIn = { getProfile: () => ok(viewer) }
const ofUser = (posts: ReturnType<typeof post>[]) => ({ getUser: () => ok(otherUser), getUserPosts: () => ok(page(posts)) })

describe('user page', () => {
  it('shows a user and their published posts', async () => {
    const { callsOf } = mockApi({
      ...signedIn,
      getUser: () => ok(otherUser),
      getUserPosts: ({ after }) => ok(after ? page([post('p2', { author: otherUser })]) : page([post('p1', { author: otherUser })], true))
    })
    const { user } = renderApp(`/users/${otherUser.id}`)

    expect(await screen.findByRole('heading', { name: otherUser.name })).toBeInTheDocument()
    expect(screen.getByText(/Writing here since/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Post p1' })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Show older posts' }))

    expect(await screen.findByRole('link', { name: 'Post p2' })).toBeInTheDocument()
    expect(callsOf('getUser')).toEqual([{ id: otherUser.id }])
    expect(callsOf('getUserPosts')[0]).toEqual({ id: otherUser.id, first: 10, where: { published: { equals: true } }, orderBy: [{ createdAt: 'desc' }], expand: 'author' })
    await waitFor(() => expect(document.title).toBe(`${otherUser.name} | REST Blog`))
  })

  it('says when they have published nothing', async () => {
    mockApi({ ...signedIn, ...ofUser([]) })
    renderApp(`/users/${otherUser.id}`)

    expect(await screen.findByText(`${otherUser.name} hasn't published anything yet.`)).toBeInTheDocument()
  })

  it('says when the user does not exist', async () => {
    mockApi({ ...signedIn, ...ofUser([]), getUser: () => failure(ERROR_CODES.NOT_FOUND, 'Record not found.') })
    renderApp('/users/gone')

    expect(await screen.findByRole('heading', { name: 'User not found' })).toBeInTheDocument()
  })

  it('shows other errors', async () => {
    mockApi({ ...signedIn, ...ofUser([]), getUser: () => failure(ERROR_CODES.BAD_USER_INPUT, 'Invalid id.') })
    renderApp('/users/bad')

    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid id.')
  })

  it('shows why their posts did not load', async () => {
    mockApi({ ...signedIn, ...ofUser([]), getUserPosts: () => failure(ERROR_CODES.BAD_USER_INPUT, 'Invalid cursor.') })
    renderApp(`/users/${otherUser.id}`)

    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid cursor.')
    expect(screen.getByRole('heading', { name: otherUser.name })).toBeInTheDocument()
  })
})
