// Text for the stable error keys of the API.
const errors = {
  offline: 'Cannot reach mdtap. Is it still running?',
  unauthorized: 'This browser is not signed in.',
  forbidden: 'mdtap is not allowed to access this file.',
  not_found: 'The file no longer exists on disk.',
  conflict: 'The file changed on disk.',
  exists: 'A file with this name already exists.',
  bad_name: 'This name cannot be used for a file.',
  read_only: 'The file is read-only.',
  pdf_busy: 'Another PDF is still being made. Try again in a moment.',
  pdf_timeout: 'Making the PDF took too long.',
  pdf_too_complex: 'This document cannot be exported: part of it is too large or nests too deeply, such as a very large table.',
  pdf_too_long: 'This document is too long to export as a PDF.',
  too_large: 'The file is larger than 5 MB.',
  not_utf8: 'The file is not UTF-8 text.',
  unsupported_type: 'This file type is not supported.',
}

export const errorText = error => errors[error?.key] ?? 'Something went wrong. See the mdtap terminal for details.'

// Why a file cannot safely be edited as rich text.
export const lossText = {
  cells: 'A table row has more cells than its header, so the extra text would be dropped. Escape "|" as "\\|" or add a column.',
  footnotes: 'It uses footnotes.',
  definitions: 'It has link definitions or hidden comments that would be dropped.',
  changed: 'Some of its content, such as HTML, comments or special syntax, would be rewritten or dropped.',
  large: 'It is too large to check.',
  error: 'The rich editor cannot read it.',
}

// Why signing in again did not work.
export const signInText = {
  format: 'That is not an mdtap address. It ends in #code=…',
  elsewhere: 'That address is for another host or port. Open it in a new tab; your text stays in this one.',
  unauthorized: 'That did not sign you in. The address may be used already, or from an earlier start.',
  offline: 'Cannot reach mdtap. Is it still running?',
  internal: 'Something went wrong. See the mdtap terminal for details.',
}
