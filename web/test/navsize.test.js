import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clampWidth, defaultWidth, foldBelow, maxWidth, minWidth, readSize, settle, writeSize } from '../src/composables/navSize'

describe('file panel size', () => {
  // A plain store: the test window has no usable storage of its own.
  beforeEach(() => {
    const data = new Map()
    vi.stubGlobal('localStorage', {
      getItem: name => data.get(name) ?? null,
      setItem: (name, value) => data.set(name, String(value)),
    })
  })

  it('keeps a width between the minimum and a share of the window', () => {
    expect(clampWidth(100, 1600)).toBe(minWidth)
    expect(clampWidth(400, 1600)).toBe(400)
    expect(clampWidth(5000, 1600)).toBe(maxWidth(1600))
    expect(maxWidth(1280)).toBe(720)
    expect(maxWidth(1000)).toBe(600)
    expect(maxWidth(200)).toBe(minWidth)
  })

  it('falls back to the default for anything that is not a number', () => {
    expect(clampWidth(Number.NaN, 1600)).toBe(defaultWidth)
    expect(clampWidth(undefined, 1600)).toBe(defaultWidth)
    expect(settle(Number.NaN, 1600)).toEqual({ railed: false, width: defaultWidth })
  })

  it('folds into the rail when the edge is dragged to the left', () => {
    expect(settle(foldBelow - 1, 1600)).toEqual({ railed: true, width: null })
    expect(settle(foldBelow, 1600)).toEqual({ railed: false, width: minWidth })
    expect(settle(500, 1600)).toEqual({ railed: false, width: 500 })
  })

  it('remembers the size and survives bad stored values', () => {
    writeSize({ railed: true, width: 420 })
    expect(readSize(1600)).toEqual({ railed: true, width: 420 })

    localStorage.setItem('mdtap-nav', '{"railed":"yes","width":"wide"}')
    expect(readSize(1600)).toEqual({ railed: false, width: defaultWidth })

    localStorage.setItem('mdtap-nav', 'not json')
    expect(readSize(1600)).toEqual({ railed: false, width: defaultWidth })

    localStorage.setItem('mdtap-nav', '{"width":99999}')
    expect(readSize(1000).width).toBe(maxWidth(1000))
  })
})
