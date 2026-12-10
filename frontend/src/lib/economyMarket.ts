// Shared types and formatting for the economy tab's market views (map,
// relative strength, league timeline). The numbers come from the Go side
// (internal/collector/economy_market.go); this file only presents them.
import { currency } from '../../../docs/ko/glossary.json'
import { currentLang, locale } from './i18n.svelte'

export const api = 'poe2filter/internal/app.AppService.'

export type Result<T> = { data: T; updated: string; attempt: string }
export type Rect = { x: number; y: number; w: number; h: number }
export type MarketItem = {
  id: number
  key: string
  name: string
  korean?: string
  category: string
  prices: number[]
  volumes: number[]
}
export type MarketRow = {
  index: number
  price: number
  traded: number
  quantity: number
  change: number | null
  strength: number | null
  day: number | null
  three: number | null
}
export type MarketTile = { index: number; rect: Rect; size: number }
export type MarketView = {
  days: string[] | null
  divine: number[] | null
  items: MarketItem[] | null
  truncated?: boolean
  dayIndex: number
  median: number | null
  rows: MarketRow[] | null
  tiles: MarketTile[] | null
  up: number
  down: number
  traded: number
}
export type Query = {
  day: number
  window: number
  base: string
  metric: string
  minTraded: number
  top: number
  width: number
  height: number
}
export type Preset = {
  name: string
  category: string
  minTraded: number
  sort: string
  base: string
  window: number
  metric: string
}
export type Timeline = {
  start: string
  market: { days: string[]; divine: number[]; items: MarketItem[] }
  indices: number[][]
  basket: number[]
  volume: number[]
  volumeFull: boolean
  replay: MarketView
  missing?: string[]
}

export const categories = [
  'currency', 'ritual', 'essences', 'runes', 'fragments', 'ultimatum', 'expedition', 'breach',
  'abyss', 'delirium', 'vaultkeys', 'uncutgems', 'lineagesupportgems', 'incursion', 'idol', 'verisium', 'vaal',
]
export const presetLimit = 20
export const mapWidth = 1000
export const mapHeight = 560

export const names = new Map(Object.values(currency).map(i => [i.id, i.ko]))

export async function loadPackCurrency() {
  const response = await fetch('/patch-data/glossary.json')
  if (!response.ok) return
  const data: { currency: typeof currency } = await response.json()
  const entries = Object.values(data.currency)
  if (!entries.every(entry => typeof entry.id === 'string' && typeof entry.ko === 'string')) return
  names.clear()
  for (const entry of entries) names.set(entry.id, entry.ko)
}

export function itemName(item: MarketItem | undefined): string {
  if (!item) return ''
  return currentLang() === 'ko' ? names.get(item.key) || item.korean || item.name : item.name
}

export function pct(value: number | null | undefined, digits = 1): string {
  return value == null
    ? '—'
    : value.toLocaleString(locale(), { maximumFractionDigits: digits, signDisplay: 'exceptZero' }) + '%'
}

export function num(value: number, digits = 3): string {
  if (!(value > 0)) return '—'
  if (value >= 100000) return value.toLocaleString(locale(), { notation: 'compact', maximumSignificantDigits: digits })
  return value.toLocaleString(locale(), { maximumSignificantDigits: Math.max(digits, Math.ceil(Math.log10(value + 1))) })
}

/** Divine Orbs for an amount in Exalted Orbs; 0 when the rate is unknown. */
export function inDivine(exalted: number, divine: number): number {
  return divine > 0 ? exalted / divine : 0
}

/** Colour scheme: Korean markets show rises in red and falls in blue. */
export type Scheme = 'kr' | 'global'
const schemeKey = 'openpoe2-overlay-kr.economy.colors'
export function loadScheme(): Scheme {
  try {
    return localStorage.getItem(schemeKey) === 'global' ? 'global' : 'kr'
  } catch {
    return 'kr'
  }
}
export function saveScheme(s: Scheme) {
  try {
    localStorage.setItem(schemeKey, s)
  } catch {
    /* Storage can be unavailable; the choice then lasts for the session. */
  }
}

/** Tile colour for a change in percent, saturating at ±10%. */
export function changeColour(change: number | null | undefined, scheme: Scheme): string {
  if (change == null) return 'hsl(220 6% 24%)'
  const t = Math.min(Math.abs(change) / 10, 1)
  const up = scheme === 'kr' ? 2 : 140
  const down = scheme === 'kr' ? 215 : 2
  if (Math.abs(change) < 0.05) return 'hsl(220 6% 28%)'
  return `hsl(${change > 0 ? up : down} ${25 + 45 * t}% ${24 + 12 * t}%)`
}

export function dateLabel(iso: string | undefined): string {
  if (!iso) return ''
  return new Date(iso).toLocaleDateString(locale(), { month: 'short', day: 'numeric', timeZone: 'UTC' })
}
