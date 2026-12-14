import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { ERROR_CODES } from '../api/errors'
import { page, viewer } from '../testing/fixtures'
import { failure, mockApi, noContent, ok } from '../testing/api'
import { renderApp } from '../testing/render'

const signedIn = { getProfile: () => ok(viewer) }

const section = (name: string) => within(screen.getByRole('region', { name }))

describe('account', () => {
  it('saves the profile and shows the new name', async () => {
    const { callsOf } = mockApi({ ...signedIn, updateProfile: ({ body }) => ok({ ...viewer, ...body }) })
    const { user } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    const profile = section('Profile')

    expect(profile.getByLabelText('Age')).toHaveValue(30)
    await user.clear(profile.getByLabelText('Name'))
    await user.type(profile.getByLabelText('Name'), 'Jane Q. Writer')
    await user.clear(profile.getByLabelText('Age'))
    await user.click(profile.getByRole('button', { name: 'Save profile' }))

    expect(await profile.findByRole('status')).toHaveTextContent('Profile saved.')
    expect(screen.getByRole('link', { name: 'Jane Q. Writer' })).toBeInTheDocument()
    expect(callsOf('updateProfile')).toEqual([{ body: { name: 'Jane Q. Writer', age: null } }])
  })

  it('saves an age', async () => {
    const { callsOf } = mockApi({ getProfile: () => ok({ ...viewer, age: null }), updateProfile: ({ body }) => ok({ ...viewer, ...body }) })
    const { user } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    await user.type(section('Profile').getByLabelText('Age'), '31')
    await user.click(section('Profile').getByRole('button', { name: 'Save profile' }))

    await section('Profile').findByRole('status')
    expect(callsOf('updateProfile')).toEqual([{ body: { name: viewer.name, age: 31 } }])
  })

  it('changes the email with the current password', async () => {
    const { callsOf } = mockApi({ ...signedIn, updateEmail: ({ body }) => ok({ ...viewer, email: body.email }) })
    const { user } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    const email = section('Email')

    await user.clear(email.getByLabelText('Email'))
    await user.type(email.getByLabelText('Email'), 'new@example.com')
    await user.type(email.getByLabelText('Current password'), 'correct horse battery')
    await user.click(email.getByRole('button', { name: 'Change email' }))

    expect(await email.findByRole('status')).toHaveTextContent('Email changed.')
    expect(email.getByLabelText('Current password')).toHaveValue('')
    expect(email.getByLabelText('Email')).toHaveValue('new@example.com')
    expect(callsOf('updateEmail')).toEqual([{ body: { email: 'new@example.com', currentPassword: 'correct horse battery' } }])
  })

  it('shows why the email was not changed', async () => {
    mockApi({ ...signedIn, updateEmail: () => failure(ERROR_CODES.BAD_USER_INPUT, 'Email taken') })
    const { user } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    await user.type(section('Email').getByLabelText('Current password'), 'correct horse battery')
    await user.click(section('Email').getByRole('button', { name: 'Change email' }))

    expect(await section('Email').findByRole('alert')).toHaveTextContent('Email taken')
  })

  it('changes the password', async () => {
    const { callsOf } = mockApi({ ...signedIn, updatePassword: () => ok(viewer) })
    const { user } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    const password = section('Password')

    await user.type(password.getByLabelText('Current password'), 'correct horse battery')
    await user.type(password.getByLabelText('New password'), 'battery staple horse')
    await user.type(password.getByLabelText('Confirm new password'), 'battery staple')

    expect(password.getByText('The passwords differ.')).toBeInTheDocument()
    expect(password.getByRole('button', { name: 'Change password' })).toBeDisabled()

    await user.type(password.getByLabelText('Confirm new password'), ' horse')
    await user.click(password.getByRole('button', { name: 'Change password' }))

    expect(await password.findByRole('status')).toHaveTextContent('Password changed.')
    expect(password.getByLabelText('Current password')).toHaveValue('')
    expect(callsOf('updatePassword')).toEqual([{ body: { currentPassword: 'correct horse battery', newPassword: 'battery staple horse', confirmPassword: 'battery staple horse' } }])
  })

  it('deletes the account, after confirming, and logs out', async () => {
    const { callsOf } = mockApi({ ...signedIn, deleteAccount: () => noContent(), logout: () => noContent(), getPosts: () => ok(page([])) })
    const { user, router } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    await user.click(section('Delete account').getByRole('button', { name: 'Delete account' }))
    await user.click(section('Delete account').getByRole('button', { name: 'Keep it' }))
    await user.click(section('Delete account').getByRole('button', { name: 'Delete account' }))
    await user.click(section('Delete account').getByRole('button', { name: 'Delete my account' }))

    await screen.findByRole('link', { name: 'Log in' })
    expect(router.state.location.pathname).toBe('/')
    expect(callsOf('deleteAccount')).toHaveLength(1)
    expect(callsOf('logout')).toHaveLength(1)
  })

  it('ends the session after deleting the account even when clearing the cookies fails', async () => {
    mockApi({ ...signedIn, deleteAccount: () => noContent(), logout: () => failure(ERROR_CODES.TOO_MANY_REQUESTS), getPosts: () => ok(page([])) })
    const { user, router } = renderApp('/account')

    await screen.findByRole('heading', { name: 'Your account' })
    await user.click(section('Delete account').getByRole('button', { name: 'Delete account' }))
    await user.click(section('Delete account').getByRole('button', { name: 'Delete my account' }))

    await screen.findByRole('link', { name: 'Log in' })
    expect(router.state.location.pathname).toBe('/')
  })
})
