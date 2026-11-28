// A YAML (---) or TOML (+++) block at the very start, with the blank lines after it.
const frontmatter = /^(---|\+\+\+)[ \t]*\n(?![ \t]*\n)(?:[^\n]*\n)*?(?:\1|\.\.\.)[ \t]*(?:\n(?:[ \t]*\n)*|$)/

// splitDocument separates the frontmatter, which the rich editor never sees.
export function splitDocument(text) {
  const front = frontmatter.exec(text)?.[0] ?? ''

  return { front, body: text.slice(front.length) }
}

export function joinDocument(front, body) {
  const gap = front && body && !front.endsWith('\n') ? '\n' : ''

  return front + gap + body
}
