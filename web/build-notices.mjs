// Writes ../THIRD_PARTY_NOTICES.md: what ships in the binaries, with the license
// text of each component, which the licenses require to travel with them. The
// web app's packages are those that the build really includes (found through
// its source maps); the Go modules are those the binaries are linked from.
// Run it with "npm run notices" after a dependency changes.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { filterThemes } from './plantuml-themes.js'

const web = dirname(fileURLToPath(import.meta.url))
const root = resolve(web, '..')
const require = createRequire(import.meta.url)
const text = file => readFileSync(file, 'utf8').replace(/\r\n/g, '\n').replace(/\s+$/, '')
const notice = name => text(join(web, 'notices', name))

// Packages: the ones of the build, plus what is copied without being bundled.
function bundledPackages() {
  const out = mkdtempSync(join(tmpdir(), 'verso-notices-'))
  const found = new Set()

  try {
    execFileSync('npx', ['vite', 'build', '--sourcemap', '--outDir', out, '--emptyOutDir', '--logLevel', 'error'], { cwd: web, stdio: 'inherit' })
    for (const entry of readdirSync(out, { recursive: true, withFileTypes: true })) {
      if (!entry.isFile() || !entry.name.endsWith('.map'))
        continue
      const map = JSON.parse(readFileSync(join(entry.parentPath, entry.name), 'utf8'))

      for (const source of map.sources ?? []) {
        const path = resolve(entry.parentPath, source).replaceAll('\\', '/')
        const match = /^(.*\/node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(path)

        if (match)
          found.add(match[1])
      }
    }
  }
  finally {
    rmSync(out, { recursive: true, force: true })
  }
  if (found.size < 20)
    throw new Error(`only ${found.size} packages found in the build; its source maps may have changed`)

  // What the app names itself may leave no code of its own in a source map, and
  // the fonts are copied by the style sheets.
  const own = JSON.parse(readFileSync(join(web, 'package.json'), 'utf8')).dependencies
  for (const name of Object.keys(own))
    found.add(join(web, 'node_modules', name).replaceAll('\\', '/'))

  return [...found]
}

// The license of a package, with the NOTICE file that some licenses (Apache-2.0)
// make part of it.
function licenseFile(dir) {
  const files = readdirSync(dir)
  const names = files.filter(name => /^(licen[sc]e|copying|unlicen[sc]e)([.-]|$)/i.test(name)).sort()
  const first = names.find(name => /^licen[sc]e/i.test(name)) ?? names[0]
  const isNotice = name => /^(notice|third[_-]party[_-](notices?|licen[sc]es?))([.-]|$)/i.test(name)
  const notices = files.filter(isNotice).sort()

  return first ? [text(join(dir, first)), ...notices.map(name => text(join(dir, name)))].join('\n\n') : null
}

const licenseName = (value) => {
  const name = typeof value === 'string' ? value : value?.type

  return name ?? ''
}

function npmEntry(dir) {
  const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  const body = licenseFile(dir)

  if (!body)
    throw new Error(`${pkg.name} has no license file; add its text to notices/ and to build-notices.mjs`)
  const repository = typeof pkg.repository === 'string' ? pkg.repository : pkg.repository?.url ?? ''

  return {
    name: pkg.name,
    version: pkg.version,
    license: licenseName(pkg.license ?? pkg.licenses?.[0]) || spdx(body),
    source: pkg.homepage ?? repository.replace(/^git\+/, '').replace(/^git:/, 'https:').replace(/\.git$/, ''),
    // elkjs is a build of the Java project ELK, whose source the EPL asks us to point to.
    ...pkg.name === 'elkjs' && { source: 'https://github.com/kieler/elkjs> <https://github.com/eclipse-elk/elk' },
    texts: [body],
  }
}

function goEntries() {
  const found = new Map()

  for (const goos of ['linux', 'windows']) {
    const listing = execFileSync('go', ['list', '-deps', '-f', '{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}\t{{.Main}}{{end}}', './...'], {
      cwd: root,
      env: { ...process.env, GOOS: goos, CGO_ENABLED: '0' },
      encoding: 'utf8',
    })

    for (const line of listing.split('\n').filter(Boolean)) {
      const [path, version, dir, main] = line.split('\t')

      if (main !== 'true')
        found.set(`${path}@${version}`, { path, version, dir })
    }
  }

  return [...found.values()].map(({ path, version, dir }) => {
    const body = licenseFile(dir)

    if (!body)
      throw new Error(`${path} has no license file`)

    let license = /^(golang\.org\/x\/|github\.com\/pkg\/)/.test(path) && /Redistribution/.test(body) ? (/Neither the name/.test(body) ? 'BSD-3-Clause' : 'BSD-2-Clause') : spdx(body)
    // A NOTICE can say that some files keep another license, as go-yaml's libyaml port does.
    if (/covered by their original MIT license/.test(body) && !license.includes('MIT'))
      license += ' AND MIT'

    return {
      name: path,
      version,
      license,
      source: `https://pkg.go.dev/${path}`,
      texts: [body],
    }
  })
}

// The licenses of the Go modules, from their texts, so a change in one is noticed.
function spdx(body) {
  if (/^MIT License|Permission is hereby granted, free of charge/m.test(body))
    return 'MIT'
  if (/Redistribution and use in source and binary forms/.test(body))
    return /Neither the name/.test(body) ? 'BSD-3-Clause' : 'BSD-2-Clause'
  if (/Apache License/.test(body))
    return 'Apache-2.0'
  throw new Error(`unknown license text: ${body.slice(0, 60)}`)
}

const read = path => text(join(root, path))
const goroot = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim()
const iconVersion = name => JSON.parse(readFileSync(require.resolve(`@iconify-json/${name}/package.json`), 'utf8')).version

// What has no package of its own, or ships inside another one.
const extras = [
  { name: 'Go standard library and runtime', license: 'BSD-3-Clause', source: 'https://go.dev', texts: [text(join(goroot, 'LICENSE'))] },
  { name: 'Graphviz (compiled into Viz.js)', license: 'EPL-2.0', source: 'https://gitlab.com/graphviz/graphviz', texts: [notice('graphviz-EPL-2.0.txt')] },
  { name: 'Expat (compiled into Viz.js)', license: 'MIT', source: 'https://github.com/libexpat/libexpat', texts: [notice('expat-COPYING.txt')] },
  { name: 'Viz.js (in the PlantUML engine)', version: '3.24.0', license: 'MIT', source: 'https://github.com/mdaines/viz-js', texts: [notice('viz-js-LICENSE.txt')] },
  { name: 'TeaVM runtime (in the PlantUML engine)', license: 'Apache-2.0', source: 'https://github.com/konsoletyper/teavm', texts: [notice('teavm-LICENSE.txt'), notice('teavm-NOTICE.txt')] },
  {
    name: 'Twemoji graphics (PlantUML emoji)',
    license: 'CC-BY-4.0',
    source: 'https://github.com/twitter/twemoji',
    credit: 'Graphics by Twitter, Inc. and other contributors, licensed under CC BY 4.0 (https://creativecommons.org/licenses/by/4.0/). They are repackaged as drawing data in PlantUML\'s emoji.js, which is a change.',
    texts: [notice('twemoji-LICENSE-GRAPHICS.txt')],
  },
  { name: 'Open Iconic (PlantUML icons)', license: 'MIT', source: 'https://github.com/iconic/open-iconic', texts: [notice('open-iconic-ICON-LICENSE.txt')] },
  { name: 'BoxIcons v2 (icons, via @iconify-json/bx)', version: iconVersion('bx'), license: 'MIT', source: 'https://github.com/box-icons/boxicons', texts: [notice('boxicons-LICENSE.txt')] },
  {
    name: 'Material Design Icons (icons, via @iconify-json/mdi)',
    version: iconVersion('mdi'),
    license: 'Apache-2.0',
    source: 'https://github.com/Templarian/MaterialDesign',
    credit: 'Icons by Pictogrammers (Templarian/MaterialDesign), under the Apache License 2.0 below.',
    texts: [notice('mdi-LICENSE.txt'), notice('teavm-LICENSE.txt')],
  },
  { name: 'DejaVu fonts (in PDF export)', version: '2.35', license: 'Bitstream Vera license, changes in the public domain', source: 'https://dejavu-fonts.github.io', texts: [read('internal/pdf/fonts/LICENSE')] },
  { name: 'Sneat Vuetify admin template (free), adapted', version: '2.1.0', license: 'MIT', source: 'https://github.com/themeselection/sneat-vuetify-vuejs-admin-template-free', texts: [read('web/src/@core/LICENSE')] },
]

// The extras are fixed texts; they must not drift from what ships.
const vizHeader = /^Viz\.js (\S+)/m.exec(readFileSync(require.resolve('@plantuml/core/viz-global.js'), 'utf8'))?.[1]
const viz = extras.find(e => e.name.startsWith('Viz.js'))

if (vizHeader !== viz.version)
  throw new Error(`PlantUML now ships Viz.js ${vizHeader}; check the Viz.js, Graphviz and Expat entries and the text in web/notices/`)
const iconPrefixes = /const prefixes = \[([^\]]*)\]/.exec(readFileSync(join(web, 'build-icons.mjs'), 'utf8'))?.[1].replace(/['\s]/g, '')

if (iconPrefixes !== 'bx,mdi')
  throw new Error(`build-icons.mjs now uses the icon sets ${iconPrefixes}; update the icon entries in build-notices.mjs`)

const entries = [...bundledPackages().map(npmEntry), ...goEntries(), ...extras]
  .sort((a, b) => a.name.localeCompare(b.name, 'en', { sensitivity: 'base' }) || (a.version ?? '').localeCompare(b.version ?? ''))

// PlantUML's themes have no license file; each states its author and license.
const themes = filterThemes(readFileSync(require.resolve('@plantuml/core/themes.js'), 'utf8')).themes
// Where each theme comes from decides its license text. The authors' own repositories are the only
// source of a text; a theme from an unknown one stops the build until it is looked at.
const themeSources = [
  { match: /bschwarz\/puml-themes/, label: 'PlantUML themes by Brett Schwarz (MIT)', body: notice('puml-themes-bschwarz-LICENSE.txt') },
  { match: /future-architect\/puml-themes/, label: 'PlantUML themes by future-architect (Apache-2.0)', body: notice('puml-themes-future-architect-LICENSE.txt') },
  {
    match: /Drakemor\/RedDress-PlantUML/,
    label: 'PlantUML themes reddress-* by Drakemor (MIT)',
    body: 'These themes state in their own header that they are under the MIT License, by their author Drakemor, and the\nREADME of their upstream repository (https://github.com/Drakemor/RedDress-PlantUML) says "Licence: MIT". The\nrepository publishes no license file and no copyright line, so no further text can be given here.',
  },
]
const themeTexts = new Map()

for (const theme of themes) {
  const origin = themeSources.find(item => item.match.test(theme.source))

  if (!origin)
    throw new Error(`theme ${theme.name} comes from ${theme.source}, which has no license text in build-notices.mjs`)
  themeTexts.set(origin.label, origin.body)
}

const fence = body => `${'`'.repeat(Math.max(3, ...[...body.matchAll(/`{3,}/g)].map(m => m[0].length + 1)))}`
const cell = value => String(value ?? '').replaceAll('|', '\\|')

// One copy of each distinct text, with the components it belongs to.
const groups = new Map()

for (const entry of entries) {
  const body = entry.texts.join('\n\n')
  const key = createHash('sha256').update(body).digest('hex')

  if (!groups.has(key))
    groups.set(key, { body, names: [] })
  groups.get(key).names.push(`${entry.name}${entry.version ? ` ${entry.version}` : ''}`)
}
for (const [label, body] of themeTexts) {
  const key = createHash('sha256').update(body).digest('hex')

  if (!groups.has(key))
    groups.set(key, { body, names: [] })
  groups.get(key).names.push(label)
}

const lines = [
  '# Third-party notices',
  '',
  'verso is released under the [MIT License](https://github.com/r2b1d1/verso/blob/main/LICENSE). Its binaries and web app also contain the software below,',
  'each under its own license. The text of every license follows the tables, as the licenses require.',
  '',
  'Graphviz and ELK (elkjs) are used under the Eclipse Public License 2.0; their source code is at the links below',
  '(for elkjs, the second link is the Java project that it is built from).',
  'DOMPurify is used under Apache-2.0. This file is generated by `npm run notices` (`make notices`).',
  '',
  '| Component | Version | License | Source |',
  '|---|---|---|---|',
  ...entries.map(e => `| ${cell(e.name)} | ${cell(e.version)} | ${cell(e.license)} | <${e.source}> |`),
  '',
]
const credits = entries.filter(e => e.credit)

if (credits.length)
  lines.push('## Credits', '', ...credits.map(e => `- **${e.name}**: ${e.credit}`), '')
lines.push(
  '## PlantUML themes',
  '',
  'The themes shipped with the PlantUML engine. Themes that are under other licenses, or state none, are left out.',
  'The copyright holder of a theme is its author; the license texts are under "License texts".',
  '',
  '| Theme | Author | License | Source |',
  '|---|---|---|---|',
  ...themes.map(t => `| PlantUML theme \`${t.name}\` | ${cell(t.author.replace(/\[([^\]]+)\]\([^)]*\)/, '$1'))} | ${cell(t.license)} | <${t.source}> |`),
  '',
  '## License texts',
  '',
)
for (const { body, names } of [...groups.values()].sort((a, b) => a.names[0].localeCompare(b.names[0], 'en', { sensitivity: 'base' }))) {
  const mark = fence(body)

  lines.push(`### ${names.join(', ')}`, '', `${mark}text`, body, mark, '')
}

writeFileSync(join(root, 'THIRD_PARTY_NOTICES.md'), `${lines.join('\n').replace(/\n+$/, '')}\n`)
console.log(`${entries.length} components, ${themes.length} themes, ${groups.size} license texts`)
