// Text for the stable error keys of the API.
const errors = {
  offline: 'Cannot reach verso. Is it still running?',
  unauthorized: 'This browser is not signed in.',
  forbidden: 'verso is not allowed to access this file.',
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
  too_many_comments: 'There are too many comments. Resolve some first.',
  not_utf8: 'The file is not UTF-8 text.',
  unsupported_type: 'This file type is not supported.',
  no_site_map: 'The site has no site map yet.',
  bad_site_map: 'The site map cannot be used.',
  bad_svg: 'The drawing of a diagram was refused.',
  site_busy: 'Another site build is still running. Try again in a moment.',
  site_unavailable: 'Building sites needs the .verso folder in your home directory, which verso could not create.',
  download_failed: 'The download failed.',
  build_failed: 'Hugo could not build the site.',
}

export const errorText = error => errors[error?.key] ?? 'Something went wrong. See the verso terminal for details.'

// The text of an error with what the server said about the user's own files.
export const detailedErrorText = error => [errorText(error), error?.data?.detail].filter(Boolean).join(' ')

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
  format: 'That is not an verso address. It ends in #code=…',
  elsewhere: 'That address is for another host or port. Open it in a new tab; your text stays in this one.',
  unauthorized: 'That did not sign you in. The address may be used already, or from an earlier start.',
  offline: 'Cannot reach verso. Is it still running?',
  internal: 'Something went wrong. See the verso terminal for details.',
}
