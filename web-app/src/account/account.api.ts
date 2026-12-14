import { api, request } from '../api/client'
import type { Schemas, Viewer } from '../api/schema'

export const updateProfile = (body: Schemas['UpdateProfileInput']): Promise<Viewer> => request(() => api.PATCH('/me', { body }))

export const updateEmail = (body: Schemas['UpdateEmailInput']): Promise<Viewer> => request(() => api.PUT('/me/email', { body }))

export const updatePassword = (body: Schemas['UpdatePasswordInput']): Promise<Viewer> => request(() => api.PUT('/me/password', { body }))

export const deleteAccount = (): Promise<void> => request(() => api.DELETE('/me'))
