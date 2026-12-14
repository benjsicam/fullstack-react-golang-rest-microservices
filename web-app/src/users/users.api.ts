import { api, request } from '../api/client'
import type { PublicUser } from '../api/schema'

/** A user, as anyone signed in sees them: no email unless it is their own. */
export type UserProfile = Pick<PublicUser, 'id' | 'name' | 'createdAt'>

export const fetchUser = (id: string): Promise<UserProfile> => request(() => api.GET('/users/{id}', { params: { path: { id } } }))
