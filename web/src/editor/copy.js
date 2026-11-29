// The button that copies a code block with one click.
const label = 'Copy code'
const shownFor = 2000

const states = {
  ready: ['mdi-content-copy', label],
  done: ['mdi-check', 'Copied'],
  failed: ['mdi-alert-circle-outline', 'Cannot copy. Select the code and copy it yourself.'],
}

// Wraps block, so that the button stays put while long lines scroll. text returns
// what to copy at the time of the click.
export function withCopyButton(block, text) {
  const wrapper = document.createElement('div')
  const button = document.createElement('button')
  const icon = document.createElement('i')
  let timer

  const show = state => {
    const [name, title] = states[state]

    icon.className = name
    button.title = title
    button.setAttribute('aria-label', title)
  }

  wrapper.className = 'code-block'
  button.type = 'button'
  button.className = 'copy-code'
  button.contentEditable = 'false'
  icon.setAttribute('aria-hidden', 'true')
  button.append(icon)
  show('ready')
  // The cursor stays where it is in the editor.
  button.addEventListener('mousedown', event => event.preventDefault())
  button.addEventListener('click', async event => {
    // Not a click on a link around the block.
    event.preventDefault()
    event.stopPropagation()
    clearTimeout(timer)
    try {
      // Without the last line break, so that pasting a command does not run it.
      await navigator.clipboard.writeText(text().replace(/\n$/, ''))
      show('done')
    }
    catch {
      show('failed')
    }
    timer = setTimeout(show, shownFor, 'ready')
  })
  // In the place of the block, if it already has one.
  block.replaceWith(wrapper)
  wrapper.append(block, button)

  return wrapper
}
