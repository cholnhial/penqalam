// Thin JSON client for the Go API. Errors come back as ApiError with the server's code
// (e.g. "email_unverified") and a message written for people.

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    /** The whole error body, for errors that carry more (e.g. already_added has the book). */
    public data: Record<string, unknown> = {},
  ) {
    super(message)
  }
}

/** `leaving`: the page may close before the answer comes. */
export async function api<T = unknown>(method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE', path: string, body?: unknown, leaving = false): Promise<T> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method,
      keepalive: leaving,
      credentials: 'same-origin',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'network', "Couldn't reach Penqalam. Check your connection and try again.")
  }
  if (res.status === 204) return undefined as T

  let data: Record<string, unknown> = {}
  try {
    data = await res.json()
  } catch {
    // not JSON (e.g. a proxy error page)
  }
  if (!res.ok) {
    throw new ApiError(
      res.status,
      typeof data.error === 'string' ? data.error : 'unknown',
      typeof data.message === 'string' ? data.message : 'Something went wrong. Try again in a moment.',
      data,
    )
  }
  return data as T
}

export function errorMessage(e: unknown): string {
  return e instanceof ApiError ? e.message : 'Something went wrong. Try again in a moment.'
}
