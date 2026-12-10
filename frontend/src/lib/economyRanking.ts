import type { MarketItem } from './economyMarket'

export type CategoryRecord = {
  days: string[] | null
  items: MarketItem[] | null
  // Last successful category fetch (UTC day). Later days may still be unknown.
  coveredThrough?: string
}

type RankedValue<T> = { entry: T; value: number; share: number; delta: number | null }

function ranked<T>(current: Map<T, number>, previous: Map<T, number>, compare: boolean): RankedValue<T>[] {
  const sum = (values: Map<T, number>) => Array.from(values.values()).reduce((a, b) => a + b, 0)
  const now = sum(current), before = sum(previous)
  return Array.from(current, ([entry, value]) => {
    const share = 100 * value / now
    return { entry, value, share, delta: compare && before > 0 ? share - 100 * (previous.get(entry) ?? 0) / before : null }
  }).sort((a, b) => b.value - a.value)
}

const dayMS = 86400000
export function offsetDate(day: string, offset: number) {
  return new Date(Date.parse(day) + offset * dayMS).toISOString().slice(0, 10)
}

export function rankMarket(records: Record<string, CategoryRecord>, end: string, length = 1) {
  const start = offsetDate(end, 1 - length)
  const prior = offsetDate(start, -7)
  const totals = new Map<string, number>(), pastTotals = new Map<string, number>()
  const byCategory = new Map<string, RankedValue<MarketItem>[]>()
  let comparable = true, covered = 0
  for (const [category, record] of Object.entries(records)) {
    const days = (record.days ?? []).map(date => date.slice(0, 10))
    const last = days.at(-1)
    if (!last || start < days[0] || (end > last && end > (record.coveredThrough ?? last))) {
      comparable = false
      continue
    }
    covered++
    const fullBaseline = prior >= days[0]
    comparable &&= fullBaseline
    const values = new Map<MarketItem, number>(), past = new Map<MarketItem, number>()
    for (const item of record.items ?? []) {
      let value = 0, previous = 0
      for (let d = 0; d < days.length; d++) {
        const traded = item.prices[d] * item.volumes[d]
        if (!(traded > 0) || !Number.isFinite(traded)) continue
        if (days[d] >= start && days[d] <= end) value += traded
        else if (days[d] >= prior && days[d] < start) previous += traded
      }
      if (value > 0) values.set(item, value)
      if (previous > 0) past.set(item, previous)
    }
    const rows = ranked(values, past, fullBaseline)
    byCategory.set(category, rows)
    if (rows.length) totals.set(category, rows.reduce((sum, row) => sum + row.value, 0))
    pastTotals.set(category, Array.from(past.values()).reduce((sum, value) => sum + value, 0))
  }
  const categories = ranked(totals, pastTotals, comparable)
  const leader = Array.from(byCategory.values()).flatMap(rows => rows.slice(0, 1)).sort((a, b) => b.value - a.value)[0]
  return { categories, byCategory, leader, covered }
}

export function divineChange(record: CategoryRecord | undefined, start: string, end: string) {
  const days = record?.days?.map(date => date.slice(0, 10)) ?? []
  const prices = record?.items?.find(item => item.key === 'divine')?.prices ?? []
  const first = prices[days.indexOf(start)], last = prices[days.indexOf(end)]
  return first > 0 && last > 0 && start !== end ? (last / first - 1) * 100 : null
}
