export class ApiError extends Error {
  constructor(key, status = 0) {
    super(key)
    this.key = key
    this.status = status
  }
}

async function call(url, { method = 'GET', body } = {}) {
  const options = { method, credentials: 'same-origin' }
  if (body !== undefined) {
    options.headers = { 'Content-Type': 'application/json', 'X-Mdtap': '1' }
    options.body = JSON.stringify(body)
  }

  let response
  try {
    response = await fetch(url, options)
  }
  catch {
    throw new ApiError('offline')
  }
  if (response.status === 204)
    return null

  const data = await response.json().catch(() => null)
  if (!response.ok || data === null)
    throw new ApiError(data?.error ?? 'internal', response.status)

  return data
}

const query = path => new URLSearchParams({ path })

export const api = {
  signIn: code => call('/api/session', { method: 'POST', body: { code } }),
  getTree: () => call('/api/tree'),
  getFile: path => call(`/api/file?${query(path)}`),
  saveFile: (path, content, baseVersion) => call('/api/file', { method: 'PUT', body: { path, content, baseVersion } }),
  createFile: path => call('/api/file', { method: 'POST', body: { path } }),
  deleteFile: (path, baseVersion) => call('/api/file', { method: 'DELETE', body: { path, baseVersion } }),
}
