// A YAML (---) or TOML (+++) block at the very start, with the blank lines after it.
const block = /^(---|\+\+\+)[ \t]*\n((?:[^\n]*\n)*?)(?:\1|\.\.\.)[ \t]*(?:\n(?:[ \t]*\n)*|$)/
// "key:" of YAML, or "key =" and "[table]" of TOML.
const setting = /^(?:[\w"'][^:\n]*:(?:[ \t]|$)|[\w."'-]+[ \t]*=|\[)/

// A divider at the start of a file looks the same, so a block that begins with
// a blank line counts only if its first real line is a setting.
function frontmatter(text) {
  const [whole, , inside] = block.exec(text) ?? []
  if (!whole)
    return ''
  if (!inside || !/^[ \t]*\n/.test(inside))
    return whole

  const first = inside.split('\n').find(line => line.trim() && !line.trim().startsWith('#'))

  return first && setting.test(first) ? whole : ''
}

// splitDocument separates the frontmatter, which the rich editor never sees.
export function splitDocument(text) {
  const front = frontmatter(text)

  return { front, body: text.slice(front.length) }
}

export function joinDocument(front, body) {
  const gap = front && body && !front.endsWith('\n') ? '\n' : ''

  return front + gap + body
}
