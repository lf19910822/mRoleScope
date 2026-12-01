import { describe, expect, it, vi } from 'vitest'

import { scrollConfigurationRailCardIntoView } from '../configuration-rail-focus'

function rectangle(top: number, height: number): DOMRect {
  return {
    bottom: top + height,
    height,
    left: 0,
    right: 0,
    toJSON: () => ({}),
    top,
    width: 0,
    x: 0,
    y: top,
  }
}

describe('configuration rail focus', () => {
  it('centers a configuration card by scrolling only the rail list', () => {
    const list = {
      clientHeight: 300,
      getBoundingClientRect: () => rectangle(100, 300),
      scrollHeight: 1000,
      scrollTo: vi.fn(),
      scrollTop: 200,
    }
    const card = {
      getBoundingClientRect: () => rectangle(650, 100),
      scrollIntoView: vi.fn(),
    }

    scrollConfigurationRailCardIntoView(list, card)

    expect(list.scrollTo).toHaveBeenCalledWith({ behavior: 'smooth', top: 650 })
    expect(card.scrollIntoView).not.toHaveBeenCalled()
  })

  it('keeps the rail scroll position within its own bounds', () => {
    const list = {
      clientHeight: 300,
      getBoundingClientRect: () => rectangle(100, 300),
      scrollHeight: 800,
      scrollTo: vi.fn(),
      scrollTop: 450,
    }
    const card = {
      getBoundingClientRect: () => rectangle(-400, 80),
      scrollIntoView: vi.fn(),
    }

    scrollConfigurationRailCardIntoView(list, card)

    expect(list.scrollTo).toHaveBeenCalledWith({ behavior: 'smooth', top: 0 })
    expect(card.scrollIntoView).not.toHaveBeenCalled()
  })
})
