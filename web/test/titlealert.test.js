import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useTitleAlert } from '@/composables/useTitleAlert'

describe('tab title alert', () => {
  let hiddenNow
  let titles
  const make = () => {
    const alerts = useTitleAlert({
      hidden: () => hiddenNow,
      setTitle: title => titles.push(title),
      now: () => Date.now(),
    })
    alerts.setBase('notes - verso')

    return alerts
  }
  const last = () => titles.at(-1)
  const comeBack = () => {
    hiddenNow = false
    document.dispatchEvent(new Event('visibilitychange'))
  }

  beforeEach(() => {
    vi.useFakeTimers()
    hiddenNow = true
    titles = []
  })
  afterEach(() => vi.useRealTimers())

  it('does nothing while the page is visible', () => {
    const a = make()
    hiddenNow = false
    a.alert()
    expect(titles).toEqual(['notes - verso'])
    expect(vi.getTimerCount()).toBe(0)
    a.stop()
  })

  it('marks the title at once and blinks', () => {
    const a = make()
    a.alert()
    expect(last()).toBe('● Updated - notes - verso')
    vi.advanceTimersByTime(1000)
    expect(last()).toBe('notes - verso')
    vi.advanceTimersByTime(1000)
    expect(last()).toBe('● Updated - notes - verso')
    a.stop()
  })

  it('says what changed, and follows the latest news while it blinks', () => {
    const a = make()
    a.alert('plan.md changed')
    expect(last()).toBe('● plan.md changed - notes - verso')
    a.alert('2 files changed')
    expect(last()).toBe('● 2 files changed - notes - verso')
    expect(vi.getTimerCount()).toBe(1)
    vi.advanceTimersByTime(1000)
    expect(last()).toBe('notes - verso')
    vi.advanceTimersByTime(1000)
    expect(last()).toBe('● 2 files changed - notes - verso')
    a.stop()
  })

  it('keeps blinking once, however many changes come', () => {
    const a = make()
    a.alert()
    a.alert()
    a.alert()
    expect(vi.getTimerCount()).toBe(1)
    a.stop()
  })

  it('stops blinking after a while but stays marked, with no timer left', () => {
    const a = make()
    a.alert()
    vi.advanceTimersByTime(31_000)
    expect(last()).toBe('● Updated - notes - verso')
    expect(vi.getTimerCount()).toBe(0)
    a.stop()
  })

  it('goes back to the plain title when the page is shown', () => {
    const a = make()
    a.alert()
    vi.advanceTimersByTime(31_000)
    comeBack()
    expect(last()).toBe('notes - verso')
    expect(vi.getTimerCount()).toBe(0)
    hiddenNow = true
    a.alert()
    expect(last()).toBe('● Updated - notes - verso')
    a.stop()
  })

  it('follows a new base title while alerting', () => {
    const a = make()
    a.alert()
    a.setBase('other - verso')
    vi.advanceTimersByTime(1000)
    expect(last()).toBe('other - verso')
    vi.advanceTimersByTime(1000)
    expect(last()).toBe('● Updated - other - verso')
    a.stop()
  })

  it('leaves nothing behind when stopped', () => {
    const a = make()
    a.alert()
    a.stop()
    expect(last()).toBe('notes - verso')
    expect(vi.getTimerCount()).toBe(0)
  })
})
