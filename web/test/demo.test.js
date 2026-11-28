// The demo folder promises certain behaviour; keep it true.
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { describe, expect, it } from 'vitest'
import { findLoss } from '@/editor/guard'
import { splitDocument } from '@/editor/markdown'
import { followLink, renderMarkdown } from '@/editor/render'

const demo = join(process.cwd(), '..', 'demo')
const files = readdirSync(demo, { recursive: true }).map(name => name.replaceAll('\\', '/'))
const documents = files.filter(name => name.endsWith('.md'))

describe('demo folder', () => {
  it.each(documents)('%s opens the way it says', name => {
    const { body } = splitDocument(readFileSync(join(demo, name), 'utf8'))

    if (name === 'guide/protected.md')
      expect(findLoss(body)).not.toBeNull()
    else
      expect(findLoss(body)).toBeNull()
  })

  it.each(documents)('%s has no broken links or images', name => {
    const holder = document.createElement('div')
    holder.append(renderMarkdown(splitDocument(readFileSync(join(demo, name), 'utf8')).body, name))

    for (const link of holder.querySelectorAll('a[href]')) {
      const target = followLink(name, link.getAttribute('href'))

      expect(target.type, link.outerHTML).not.toBe('none')
      if (target.type === 'document')
        expect(files).toContain(target.path)
      if (target.type === 'anchor')
        expect(holder.querySelector(`#${target.id}`), target.id).not.toBeNull()
    }
    for (const diagram of holder.querySelectorAll('[data-file]'))
      expect(files).toContain(diagram.dataset.file)
    for (const image of holder.querySelectorAll('img')) {
      const path = new URL(image.getAttribute('src'), 'http://mdtap').searchParams.get('path')

      expect(files).toContain(relative('.', path).replaceAll('\\', '/'))
    }
  })
})
