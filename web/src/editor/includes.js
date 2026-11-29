// PlantUML has no file system in the browser: it asks for each local file a
// diagram includes, and gets it from the folder mdtap serves.
import { errorText } from '@/messages'
import { localPath } from './paths'

// What the server hands out for including.
const includable = /\.(puml|plantuml|iuml|pu)$/i

// Bounds on what one drawing may pull in.
const maxFiles = 50
const maxSize = 200_000

// The workspace path of the file that "!include name" asks for, written in the
// file at from, or '' when it is not inside the folder. Unlike a link, the name
// is taken literally.
export function includePath(from, name) {
  const literal = name.replaceAll('\\', '/').replace(/[%?#]/g, encodeURIComponent)

  return localPath(from, literal)
}

// The engine's file loader for one drawing of the document at docPath. onFile
// sees the text of every file handed over.
export function includeLoader(docPath, load, onFile = () => {}) {
  let files = 0
  let size = 0

  // from is null for an include written in the diagram itself, otherwise the
  // path of the included file that holds it.
  return async (name, from, ok, fail) => {
    const path = includePath(from ?? docPath, name)
    if (!path)
      return fail(`${name} is outside the folder.`)
    if (!includable.test(path))
      return fail(`${path} is not a PlantUML file (.puml, .plantuml, .iuml or .pu).`)
    if (++files > maxFiles)
      return fail('The diagram includes too many files.')

    let content
    try {
      ({ content } = await load(path))
    }
    catch (error) {
      return fail(`Cannot include ${path}. ${errorText(error)}`)
    }
    size += content.length
    if (size > maxSize)
      return fail('The included files are too large to draw.')
    onFile(content)
    ok(path, content)
  }
}
