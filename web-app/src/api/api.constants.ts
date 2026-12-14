/**
 * Where the web app reaches the REST API: a path on its own origin, so that the auth cookies (SameSite=Strict) go with
 * every request and no CORS is needed. The Vite dev server, nginx (docker compose) and the Gateway API route
 * (Kubernetes) forward it to the gateway, with the prefix taken off: `/api/posts` is the gateway's `/posts`.
 */
export const API_PATH = '/api'

/**
 * The header that tells the gateway a request comes from a script of the page, not a cross-site form: a request that
 * changes data needs it, or a JSON body (see internal/gateway/middleware.go).
 */
export const CSRF_HEADER = 'x-csrf-protection'
