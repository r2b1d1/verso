// What the part of the page's address after # asks for: a sign-in code, and a
// file to open, at a heading of it. It only names things; the file is read
// through the same checks as any other.
export function parseAddress(hash) {
  const params = new URLSearchParams(hash.replace(/^#/, ''))

  return { code: params.get('code') ?? '', file: params.get('file') ?? '', heading: params.get('heading') ?? '' }
}
