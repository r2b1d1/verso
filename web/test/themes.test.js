// @vitest-environment node
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { describe, expect, it } from 'vitest'
import { filterThemes } from '../plantuml-themes.js'

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8')
const engine = readFileSync(createRequire(import.meta.url).resolve('@plantuml/core/themes.js'), 'utf8')
const run = (code) => {
  const global = {}
  new Function('globalThis', code)(global)

  return global.PLANTUML_THEMES
}
const theme = (name, license) => `g.PLANTUML_THEMES["${name}"]=${JSON.stringify(`---\nname: ${name}\nlicense: ${license}\n---\nbody`)};`

describe('PlantUML themes', () => {
  const { code, themes } = filterThemes(engine)
  const kept = run(code)

  it('ships only themes that state an allowed license', () => {
    expect(Object.keys(kept)).toEqual(themes.map(item => item.name))
    expect(themes.length).toBeGreaterThan(20)
    for (const [name, text] of Object.entries(kept))
      expect(text, name).toMatch(/^license: (MIT|Apache License, Version 2\.0)\s*$/m)
    expect(code).not.toMatch(/license: *GPL|GPL 3/)
    expect(Object.keys(kept)).not.toContain('sunlust')
    expect(Object.keys(kept)).not.toContain('plain')
    // What is kept is not changed.
    expect(kept.sketchy).toBe(run(engine).sketchy)
  })

  it('leaves out other, missing and unknown licenses', () => {
    const lines = [theme('a', 'MIT'), theme('b', 'GPL 3+'), theme('c', ''), theme('d', 'CC-BY-NC'), 'g.x = 1;']

    expect(filterThemes(lines.join('\n')).code).toBe(`${lines[0]}\n${lines[4]}`)
  })

  it('stops on a form it cannot read', () => {
    expect(() => filterThemes(`${theme('a', 'MIT')}\ng.PLANTUML_THEMES["b"] = 'x';`)).toThrow('unknown form')
    expect(() => filterThemes('nothing')).toThrow('no theme')
  })

  it('are all named in the notices', () => {
    const rows = [...read('../../THIRD_PARTY_NOTICES.md').matchAll(/^\| PlantUML theme `([^`]+)` \| ([^|]+?) \| ([^|]+?) \| <([^>]+)> \|$/gm)]
      .map(([, name, author, license, source]) => ({ name, author, license, source }))
    // A link in an author's name stands as the name alone.
    const wanted = themes.map(({ name, author, license, source }) =>
      ({ name, author: author.replace(/\[([^\]]+)\]\([^)]*\)/, '$1'), license, source }))

    expect(rows).toEqual(wanted)
  })
})
