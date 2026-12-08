export interface User {
  id: string
  username: string
  createdAt: string
}

export interface Workspace {
  id: string
  ownerId: string
  name: string
  icon: string
  color: string
  rootDocumentId: string
  createdAt: string
  updatedAt: string
}

export interface DocumentTreeItem {
  id: string
  workspaceId: string
  parentId: string | null
  isRoot: boolean
  title: string
  icon: string
  position: number
  updatedAt: string
}

export interface DocumentDetail extends DocumentTreeItem {
  contentJson: string
  contentText: string
  createdAt: string
}

export interface SearchResult {
  id: string
  parentId: string | null
  title: string
  icon: string
  snippet: string
}

export interface TrashItem {
  id: string
  workspaceId: string
  parentId: string | null
  title: string
  icon: string
  deletedAt: string
  expiresAt: string
  descendantCount: number
}

export interface SignupResponse {
  user: User
  defaultWorkspaceId: string
  defaultDocumentId: string
}

export interface ApiKey {
  id: string
  name: string
  keyPrefix: string
  allowApi: boolean
  allowMcp: boolean
  permission: 'read' | 'write'
  allWorkspaces: boolean
  workspaceIds: string[]
  lastUsedAt?: string
  createdAt: string
}

export interface CreateApiKeyInput {
  name: string
  allowApi: boolean
  allowMcp: boolean
  permission: 'read' | 'write'
  allWorkspaces: boolean
  workspaceIds?: string[]
}

export interface CreateApiKeyResponse {
  key: ApiKey
  secret: string
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'same-origin',
    headers: {
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
    ...init,
  })

  if (!res.ok) {
    let message = res.statusText || 'Request failed'
    try {
      const data = (await res.json()) as { message?: string }
      if (data?.message) message = data.message
    } catch {
      // ignore non-JSON error body
    }
    throw new ApiError(res.status, message)
  }

  if (res.status === 204) {
    return undefined as T
  }
  return (await res.json()) as T
}

export const api = {
  auth: {
    config: () => request<{ allowSignup: boolean }>('/api/auth/config'),
    me: () => request<{ user: User }>('/api/auth/me'),
    signup: (username: string, password: string) =>
      request<SignupResponse>('/api/auth/signup', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      }),
    login: (username: string, password: string) =>
      request<{ user: User }>('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      }),
    logout: () => request<void>('/api/auth/logout', { method: 'POST' }),
    updatePassword: (currentPassword: string, newPassword: string) =>
      request<void>('/api/auth/password', {
        method: 'PATCH',
        body: JSON.stringify({ currentPassword, newPassword }),
      }),
    deleteAccount: () => request<void>('/api/auth/me', { method: 'DELETE' }),
  },
  workspaces: {
    list: () => request<{ workspaces: Workspace[] }>('/api/workspaces'),
    create: (name: string) =>
      request<Workspace>('/api/workspaces', {
        method: 'POST',
        body: JSON.stringify({ name }),
      }),
    update: (
      workspaceId: string,
      patch: { name?: string; icon?: string; color?: string },
    ) =>
      request<Workspace>(`/api/workspaces/${encodeURIComponent(workspaceId)}`, {
        method: 'PATCH',
        body: JSON.stringify(patch),
      }),
    delete: (workspaceId: string) =>
      request<void>(`/api/workspaces/${encodeURIComponent(workspaceId)}`, {
        method: 'DELETE',
      }),
  },
  documents: {
    listTree: (workspaceId: string) =>
      request<{ documents: DocumentTreeItem[] }>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/documents`,
      ),
    create: (workspaceId: string, parentId: string, title = 'Untitled') =>
      request<DocumentDetail>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/documents`,
        {
          method: 'POST',
          body: JSON.stringify({ parentId, title }),
        },
      ),
    get: (workspaceId: string, docId: string) =>
      request<DocumentDetail>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(docId)}`,
      ),
    update: (
      workspaceId: string,
      docId: string,
      patch: { title?: string; icon?: string; contentJson?: string; contentText?: string },
      options?: { keepalive?: boolean },
    ) =>
      request<DocumentDetail>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(docId)}`,
        {
          method: 'PATCH',
          body: JSON.stringify(patch),
          keepalive: options?.keepalive,
        },
      ),
    move: (
      workspaceId: string,
      docId: string,
      parentId: string,
      position: number,
    ) =>
      request<void>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(docId)}/move`,
        {
          method: 'POST',
          body: JSON.stringify({ parentId, position }),
        },
      ),
    delete: (workspaceId: string, docId: string) =>
      request<void>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/documents/${encodeURIComponent(docId)}`,
        { method: 'DELETE' },
      ),
    search: (workspaceId: string, query: string) =>
      request<{ results: SearchResult[] }>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/search?q=${encodeURIComponent(query)}`,
      ),
  },
  trash: {
    list: (workspaceId: string) =>
      request<{ documents: TrashItem[] }>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/trash`,
      ),
    restore: (workspaceId: string, docId: string) =>
      request<DocumentDetail>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/trash/${encodeURIComponent(docId)}/restore`,
        { method: 'POST' },
      ),
    permanentDelete: (workspaceId: string, docId: string) =>
      request<void>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/trash/${encodeURIComponent(docId)}`,
        { method: 'DELETE' },
      ),
    empty: (workspaceId: string) =>
      request<void>(
        `/api/workspaces/${encodeURIComponent(workspaceId)}/trash`,
        { method: 'DELETE' },
      ),
  },
  keys: {
    list: () => request<{ keys: ApiKey[] }>('/api/keys'),
    create: (input: CreateApiKeyInput) =>
      request<CreateApiKeyResponse>('/api/keys', {
        method: 'POST',
        body: JSON.stringify(input),
      }),
    delete: (keyId: string) =>
      request<void>(`/api/keys/${encodeURIComponent(keyId)}`, {
        method: 'DELETE',
      }),
  },
}
