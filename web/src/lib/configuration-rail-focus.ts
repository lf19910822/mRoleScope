export interface ConfigurationRailScrollContainer {
  clientHeight: number
  getBoundingClientRect(): DOMRect
  scrollHeight: number
  scrollTo(options: ScrollToOptions): void
  scrollTop: number
}

export interface ConfigurationRailCard {
  getBoundingClientRect(): DOMRect
}

export function scrollConfigurationRailCardIntoView(
  list: ConfigurationRailScrollContainer,
  card: ConfigurationRailCard,
): void {
  const listBounds = list.getBoundingClientRect()
  const cardBounds = card.getBoundingClientRect()
  const cardCenter = cardBounds.top + cardBounds.height / 2
  const listCenter = listBounds.top + listBounds.height / 2
  const maximumScrollTop = Math.max(0, list.scrollHeight - list.clientHeight)
  const nextScrollTop = Math.min(
    maximumScrollTop,
    Math.max(0, list.scrollTop + cardCenter - listCenter),
  )

  if (Math.abs(nextScrollTop - list.scrollTop) < 1) return
  list.scrollTo({ behavior: 'smooth', top: nextScrollTop })
}
