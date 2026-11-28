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
  too_large: 'The file is larger than 5 MB.',
  not_utf8: 'The file is not UTF-8 text.',
  unsupported_type: 'This file type is not supported.',
}

export const errorText = error => errors[error?.key] ?? 'Something went wrong. See the mdtap terminal for details.'

// Why a file cannot safely be edited as rich text.
export const lossText = {
  footnotes: 'It uses footnotes.',
  definitions: 'It has link definitions or hidden comments that would be dropped.',
  changed: 'Some of its content, such as HTML or comments, would be changed or dropped.',
  large: 'It is too large to check.',
  error: 'The rich editor cannot read it.',
}
