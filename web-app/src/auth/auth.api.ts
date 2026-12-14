import { api, request } from '../api/client'
import type { Schemas, Viewer } from '../api/schema'

export const fetchViewer = (): Promise<Viewer> => request(() => api.GET('/me'))

export const signup = (body: Schemas['SignupInput']): Promise<Viewer> => request(() => api.POST('/auth/signup', { body }))

export const login = (body: Schemas['LoginInput']): Promise<Viewer> => request(() => api.POST('/auth/login', { body }))

export const logout = (): Promise<void> => request(() => api.POST('/auth/logout'))

export const forgotPassword = (body: Schemas['ForgotPasswordInput']): Promise<void> => request(() => api.POST('/auth/forgot-password', { body }))

export const resetPassword = (body: Schemas['ResetPasswordInput']): Promise<void> => request(() => api.POST('/auth/reset-password', { body }))
