export class ApiError extends Error {
  // data is the whole answer, such as the detail of a site map problem.
  constructor(key, status = 0, data = null) {
    super(key)
    this.key = key
    this.status = status
    this.data = data
  }
}

async function send(url, options) {
  try {
    return await fetch(url, options)
  }
  catch {
    throw new ApiError('offline')
  }
}

function request(method, body) {
  const options = { method, credentials: 'same-origin' }
  if (body !== undefined) {
    options.headers = { 'Content-Type': 'application/json', 'X-Verso': '1' }
    options.body = JSON.stringify(body)
  }

  return options
}

// The PDF of a document, and how many characters no font of it holds.
async function pdf(body) {
  const response = await send('/api/pdf', request('POST', body))
  if (!response.ok) {
    const data = await response.json().catch(() => null)
    throw new ApiError(data?.error ?? 'internal', response.status)
  }

  return { blob: await response.blob(), missing: Number(response.headers.get('X-Verso-Missing')) || 0 }
}

async function call(url, { method = 'GET', body } = {}) {
  const response = await send(url, request(method, body))
  if (response.status === 204)
    return null

  const data = await response.json().catch(() => null)
  if (!response.ok || data === null)
    throw new ApiError(data?.error ?? 'internal', response.status, data)

  return data
}

const query = path => new URLSearchParams({ path })

export const api = {
  exportPdf: (path, content, diagrams) => pdf({ path, content, diagrams }),
  signIn: code => call('/api/session', { method: 'POST', body: { code } }),
  getTree: () => call('/api/tree'),
  getFile: path => call(`/api/file?${query(path)}`),
  getStatus: () => call('/api/status'),
  getSeen: path => call(`/api/seen?${query(path)}`),
  getSeenBase: path => call(`/api/seen/base?${query(path)}`),
  setSeen: (path, version) => call('/api/seen', { method: 'PUT', body: { path, version } }),
  getHistory: path => call(`/api/history?${query(path)}`),
  getVersion: (path, rev) => call(`/api/history/version?${new URLSearchParams({ path, rev })}`),
  getInclude: path => call(`/api/include?${query(path)}`),
  saveFile: (path, content, baseVersion) => call('/api/file', { method: 'PUT', body: { path, content, baseVersion } }),
  createFile: path => call('/api/file', { method: 'POST', body: { path } }),
  deleteFile: (path, baseVersion) => call('/api/file', { method: 'DELETE', body: { path, baseVersion } }),
  getComments: path => call(`/api/comments?${query(path)}`),
  addComment: comment => call('/api/comments', { method: 'POST', body: comment }),
  resolveComment: id => call('/api/comments', { method: 'DELETE', body: { id } }),
  getSite: () => call('/api/site'),
  saveSite: siteMap => call('/api/site', { method: 'PUT', body: { siteMap } }),
  getSiteDiagrams: () => call('/api/site/diagrams'),
  saveSiteDiagram: (key, svg) => call('/api/site/diagram', { method: 'PUT', body: { key, svg } }),
  buildSite: allowDownload => call('/api/site/build', { method: 'POST', body: { allowDownload } }),
  reportDrawn: report => call('/api/site/drawn', { method: 'POST', body: report }),
}
