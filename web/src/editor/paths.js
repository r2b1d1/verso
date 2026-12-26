// How many parts at the start of a path name its folder: 1 when several folders
// are served as one tree, else 0. Links cannot leave their folder.
let top = 0

export function setFolderDepth(parts) {
  top = parts
}

// localPath returns the workspace path that src, written in the document at
// docPath, points to. It is '' for addresses elsewhere or outside the folder.
export function localPath(docPath, src) {
  if (!src || /^[a-z][a-z0-9+.-]*:/i.test(src) || src.startsWith('//'))
    return ''

  let local = src.split(/[?#]/)[0]
  try {
    local = decodeURIComponent(local)
  }
  catch { /* a literal percent sign */ }

  const parts = docPath.split('/').slice(0, -1)
  const floor = Math.min(top, parts.length)
  if (local.startsWith('/'))
    parts.length = floor
  for (const part of local.split('/')) {
    if (part === '..') {
      if (parts.length === floor)
        return ''
      parts.pop()
    }
    else if (part && part !== '.') {
      parts.push(part)
    }
  }

  return parts.join('/')
}

// resolveImage returns the address to display for an image of the document at
// docPath. Local images go through the API; the stored markdown is unchanged.
export function resolveImage(docPath, src) {
  if (!src)
    return ''
  // Other schemes and hosts are left to the content security policy.
  if (/^[a-z][a-z0-9+.-]*:/i.test(src) || src.startsWith('//'))
    return src

  const path = localPath(docPath, src)

  return path ? `/api/asset?${new URLSearchParams({ path })}` : ''
}
