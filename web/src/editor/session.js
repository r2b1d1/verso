// readCode finds the sign-in code in what someone pasted: the whole address
// verso printed, or the code alone. origin is the page's own.
export function readCode(input, origin) {
  const text = (input ?? '').trim()
  if (/^[A-Z2-7]{20,64}$/i.test(text))
    return { code: text }

  let address
  try {
    address = new URL(text)
  }
  catch {
    return { problem: 'format' }
  }
  const code = new URLSearchParams(address.hash.slice(1)).get('code')
  if (!code)
    return { problem: 'format' }
  // A code only works at the address it came with.
  if (address.origin !== origin)
    return { problem: 'elsewhere' }

  return { code }
}
