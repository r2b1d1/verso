// Chooses which of PlantUML's themes ship with verso: those that state a license
// listed here. A theme under another license, or under none, is left out.
const allowed = new Set(['MIT', 'Apache License, Version 2.0'])

// The engine writes its file with Windows line ends.
const entry = /^g\.PLANTUML_THEMES\["([^"]+)"\]=(".*");\r?$/

const field = (head, key) => new RegExp(`^${key}:[ \\t]*(.*)$`, 'm').exec(head)?.[1].trim() ?? ''

// Takes the code of the engine's themes.js and returns it without the themes
// that are left out, with the list of those it keeps.
export function filterThemes(code) {
  const themes = []
  const lines = code.split('\n').filter((line) => {
    const found = entry.exec(line)
    if (!found) {
      // A theme written another way must not slip through unread.
      if (/PLANTUML_THEMES\[/.test(line))
        throw new Error(`themes.js holds a theme in an unknown form: ${line.slice(0, 80)}`)

      return true
    }
    const head = JSON.parse(found[2]).split(/\n---[ \t]*(?:\n|$)/)[0]
    const license = field(head, 'license')
    if (!allowed.has(license))
      return false
    themes.push({ name: found[1], license, author: field(head, 'author'), source: field(head, 'source') })

    return true
  })
  if (!themes.length)
    throw new Error('themes.js holds no theme with a known license; its form may have changed.')

  return { code: lines.join('\n'), themes }
}
