// Writes CSS for exactly the icons the sources mention, so nothing is loaded from the network.
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { getIconsCSS } from '@iconify/utils'

const require = createRequire(import.meta.url)
const prefixes = ['bx', 'mdi']
const used = Object.fromEntries(prefixes.map(prefix => [prefix, new Set()]))

for (const entry of readdirSync('src', { recursive: true, withFileTypes: true })) {
  if (!entry.isFile() || !/\.(js|vue)$/.test(entry.name))
    continue
  const text = readFileSync(join(entry.parentPath, entry.name), 'utf8')
  for (const [, prefix, name] of text.matchAll(/['"](bx|mdi)-([a-z0-9-]+)['"]/g))
    used[prefix].add(name)
}

const css = prefixes.map(prefix => {
  const set = require(`@iconify-json/${prefix}/icons.json`)
  const names = [...used[prefix]].sort()
  const missing = names.filter(name => !set.icons[name] && !set.aliases?.[name])
  if (missing.length)
    throw new Error(`unknown ${prefix} icons: ${missing.join(', ')}`)

  return getIconsCSS(set, names, { iconSelector: '.{prefix}-{name}', mode: 'mask' })
})

writeFileSync('src/plugins/vuetify/icons.css', css.join('\n'))
