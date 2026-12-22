const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api'

// Short-lived GET cache. It removes duplicate calls when the user changes
// pages or several components ask for the same list. Any change request clears
// the cache so the next read is fresh.
const CACHE_TTL_MS = 5000
const responseCache = new Map()
const inFlightReads = new Map()

function readCookie(name) {
  const match = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'))
  return match ? decodeURIComponent(match[1]) : ''
}

export function invalidateApiCache() {
  responseCache.clear()
}

async function executeRequest(path, options, method) {
  const headers = {
    ...(options.headers || {}),
  }
  const isFormData = typeof FormData !== 'undefined' && options.body instanceof FormData
  if (options.body !== undefined && !isFormData) {
    headers['Content-Type'] = 'application/json'
  }
  if (method !== 'GET' && method !== 'HEAD') {
    const csrf = readCookie('csrf')
    if (csrf) headers['X-CSRF-Token'] = csrf
  }
  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    method,
    credentials: 'include',
    headers,
  })

  if (!response.ok) {
    const message = (await response.text()).trim()
    const error = new Error(message || `Request failed (${response.status})`)
    error.status = response.status
    throw error
  }

  const contentType = response.headers.get('content-type') || ''
  const responseText = await response.text()
  if (!responseText.trim()) return null
  return contentType.includes('application/json')
    ? JSON.parse(responseText)
    : null
}

function request(path, options = {}) {
  const method = (options.method || 'GET').toUpperCase()
  const isRead = method === 'GET' || method === 'HEAD'
  const canCache = method === 'GET' && options.cache !== false

  if (method !== 'GET' && method !== 'HEAD') {
    invalidateApiCache()
  }

  if (canCache) {
    const cached = responseCache.get(path)
    if (cached && cached.expiresAt > Date.now()) {
      return Promise.resolve(cached.value)
    }
    if (inFlightReads.has(path)) {
      return inFlightReads.get(path)
    }
  }

  const promise = executeRequest(path, options, method)

  if (canCache) {
    inFlightReads.set(path, promise)
    promise
      .then((value) => {
        responseCache.set(path, { value, expiresAt: Date.now() + CACHE_TTL_MS })
      })
      .catch(() => {})
      .finally(() => {
        inFlightReads.delete(path)
      })
  } else if (!isRead) {
    promise.then(invalidateApiCache, invalidateApiCache)
  }
  return promise
}

export function login({ username, password, schoolCode }) {
  return request('/login', {
    method: 'POST',
    body: JSON.stringify({ username, password, schoolCode: schoolCode || '' }),
  })
}

export function logout() {
  return request('/logout', { method: 'POST' })
}

export function apiGet(path, options) {
  return request(path, options)
}

export function apiPost(path, body) {
  return request(path, { method: 'POST', body: JSON.stringify(body ?? {}) })
}

export function apiPut(path, body) {
  return request(path, { method: 'PUT', body: JSON.stringify(body ?? {}) })
}

export function apiDelete(path) {
  return request(path, { method: 'DELETE' })
}

export function apiUpload(path, formData) {
  return request(path, { method: 'POST', body: formData })
}

export async function apiDownload(path, filename) {
  const response = await fetch(`${API_BASE}${path}`, { credentials: 'include' })
  if (!response.ok) {
    const message = (await response.text()).trim()
    throw new Error(message || `Download failed (${response.status})`)
  }
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
