// Addresses, titles, picture descriptions and code languages come from pasted
// web pages too. Written as they are, they could end their markdown syntax and
// leave live HTML in the file.

// A "\" that would escape the character after it, or whatever closes the value.
const pair = String.raw`\\[!-/:-@[-\x60{-~]`

const oneLine = value => value.replace(/\s*[\r\n]+\s*/g, ' ')

// A title stands between quotes.
export const safeTitle = value => (value
  ? oneLine(value).replace(/\\(?=[!-/:-@[-`{-~]|$)|["<>]/g, '\\$&')
  : value)

// A description stands between "[" and "]". The reader keeps most escapes in it,
// so one that is there already stays as it is.
export function safeAlt(value) {
  if (!value)
    return value
  // A backtick without a partner would take the "]" into a code span.
  const odd = (value.match(/(?<!\\)`/g)?.length ?? 0) % 2 === 1
  const special = new RegExp(`${pair}|[\\\\\\[\\]<>${odd ? '`' : ''}]`, 'g')

  return oneLine(value).replace(special, found => (found.length === 2 ? found : `\\${found}`))
}

const encode = character => `%${character.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0')}`

// An address with spaces or brackets needs "<…>" to remain a link.
export function safeAddress(value) {
  if (!value)
    return value
  // eslint-disable-next-line no-control-regex
  const address = value.replace(/[<>\x00-\x1f\x7f]|\\(?=[!-/:-@[-`{-~]|$)/g, encode)

  return /[\s()]/.test(address) || address !== value && /[<>]/.test(value) ? `<${address}>` : address
}

// A language is one word on the fence line.
export const safeLanguage = value => /^[^\s`<>]*/.exec(value ?? '')[0]
