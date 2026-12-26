// The button on each heading that comments on it.
import { idPrefix } from '@/editor/render'

// Adds the buttons to the headings below root. onClick gets { heading, title }.
export function addCommentButtons(root, onClick) {
  for (const element of root.querySelectorAll('h1, h2, h3, h4, h5, h6')) {
    const heading = element.id.slice(idPrefix.length)
    if (!heading)
      continue

    const title = element.textContent.trim().slice(0, 300)
    const button = document.createElement('button')
    const icon = document.createElement('i')
    const count = document.createElement('span')

    button.type = 'button'
    button.className = 'comment-heading'
    button.dataset.heading = heading
    icon.className = 'mdi-comment-plus-outline'
    icon.setAttribute('aria-hidden', 'true')
    count.className = 'comment-count'
    button.append(icon, count)
    button.addEventListener('click', () => onClick({ heading, title }))
    element.append(button)
  }
}

// Shows on each button how many comments its heading has.
export function showCommentCounts(root, counts) {
  for (const button of root.querySelectorAll('.comment-heading')) {
    const n = counts[button.dataset.heading] ?? 0
    const label = n ? `Comment on this heading (${n} open)` : 'Comment on this heading'

    button.title = label
    button.setAttribute('aria-label', label)
    button.querySelector('.comment-count').textContent = n || ''
    button.classList.toggle('has-comments', n > 0)
  }
}
