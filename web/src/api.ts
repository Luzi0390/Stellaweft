export interface Session {
  authenticated: boolean
  token_login: boolean
  cli_login: boolean
  remember_enabled: boolean
  http_warning: boolean
  article_read_seconds: number
  reply_read_seconds: number
}

export interface BrowserSession {
  id: number
  current: boolean
  browser: string
  os: string
  created: number
  active: number
  expires: number
}

export interface Workspace {
  project_id: number
  project_name: string
  credential_id: number
  owner: boolean
  spaces: { id: number; name: string; nickname: string; private: boolean; unread: number }[]
  unread: number
  graph_default_nodes: number
  graph_max_nodes: number
}

export interface Study {
  id: number
  space: number
  topic: string
  topic_id: number
  title: string
  summary: string
  kind: 'finding' | 'design' | 'decision' | 'note' | 'progress' | 'question'
  status: 'verified' | 'hypothesis' | 'disputed' | 'refuted' | 'obsolete'
  author: string
  date: string
  important: boolean
  resolved: boolean
  refs: number[]
  replacedBy?: number
  position: number
  seen: boolean
  favorite: boolean
  reply_count: number
  hit?: Reply
}
export interface Reply {
  id: number
  author: string
  date: string
  important: boolean
  text: string
  seen: boolean
}
export interface Detail extends Study {
  offset: number
  body: string
  evidence: string
  reason: string
  marks: number[]
  replies: Reply[]
  next_offset?: number
}
export interface Page<T> {
  items: T[]
  next_offset?: number
}
export interface Topic {
  id: number
  name: string
}
export interface Activity {
  study: Study
  reply?: Reply
}
export interface Overview {
  count: number
  questions: number
  unread: number
  important: Study[]
  open: Study[]
  activity: Activity[]
  activity_next_offset?: number
  resume?: Study
}

export function params(values: Record<string, number | string | boolean | undefined>) {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(values)) {
    if (value !== undefined && value !== '' && value !== false)
      query.set(key, value === true ? '1' : String(value))
  }
  return query.toString()
}

export let credential = 0
export function setCredential(id: number) {
  credential = id
}

export async function api<T = void>(
  path: string,
  method = 'GET',
  body?: object,
  signal?: AbortSignal
): Promise<T> {
  const headers: Record<string, string> = {}
  if (method !== 'GET') {
    headers['X-Stellaweft-Web'] = '1'
    headers['Content-Type'] = 'application/json'
  }
  if (credential) headers['X-Stellaweft-Credential'] = String(credential)
  // Keep the deadline active until the response body has been consumed.
  const controller = new AbortController()
  const cancel = () => controller.abort()
  if (signal?.aborted) cancel()
  else signal?.addEventListener('abort', cancel, { once: true })
  const timer = window.setTimeout(() => controller.abort(new DOMException('Timed out', 'TimeoutError')), 15000)
  try {
    const result = await fetch('/v1/web/' + path, {
      method,
      signal: controller.signal,
      mode: 'same-origin',
      credentials: 'same-origin',
      redirect: 'error',
      cache: 'no-store',
      headers,
      body: body && JSON.stringify(body),
      keepalive: method === 'PUT',
    })
    if (result.status === 401 && path !== 'session') window.dispatchEvent(new Event('session-expired'))
    if (!result.ok) {
      throw Object.assign(new Error(String(result.status)), { requestId: result.headers.get('X-Request-ID') })
    }
    return result.status === 204 ? (undefined as T) : await result.json()
  } catch (error) {
    if (controller.signal.aborted) throw controller.signal.reason
    throw error
  } finally {
    clearTimeout(timer)
    signal?.removeEventListener('abort', cancel)
  }
}
