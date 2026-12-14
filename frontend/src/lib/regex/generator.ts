export type Language = 'ko' | 'en'
export type Category = 'waystone' | 'tablet' | 'relic' | 'core'
export interface Modifier {
  id: string
  category: string
  en: string
  ko: string
  koDB?: string
  koPattern?: string
  enPattern?: string
  stat?: string
  ranges?: number[][]
}
export interface Choice {
  state: 'include' | 'exclude'
  min?: number
  factor?: number
}
export type Choices = Record<string, Choice>
export type Mode = 'or' | 'and' | 'count'
export const limit = 250
const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

// Integer intervals with the same leading digits share a branch. A separate
// branch covers all longer numbers, including rolls beyond the database range.
function integerMinimum(min: number): string {
  if (!Number.isSafeInteger(min) || min < 0) throw new RangeError('minimum')
  if (min === 0) return '[0-9]+'
  const digits = String(min)
  const parts = [digits]
  for (let i = digits.length - 1; i >= 0; i--) {
    const next = Number(digits[i]) + 1
    if (next > 9) continue
    const rest = digits.length - i - 1
    parts.push(digits.slice(0, i) + (next === 9 ? '9' : `[${next}-9]`) +
      (rest === 0 ? '' : rest === 1 ? '[0-9]' : `[0-9]{${rest}}`))
  }
  parts.push(`[1-9][0-9]{${digits.length},}`)
  return '(' + parts.join('|') + ')'
}

export function atLeast(min: number): string {
  const integer = Math.floor(min)
  if (integer === min) return integerMinimum(min)
  // PoE2DB decimal rolls use tenths (dodge roll distance).
  const tenth = Math.round((min - integer) * 10)
  if (tenth < 1 || tenth > 9 || Math.abs(integer + tenth / 10 - min) > 1e-9) throw new RangeError('precision')
  return `(${integer}\\.[${tenth}-9][0-9]*|${integerMinimum(integer + 1)}(\\.[0-9]+)?)`
}

function whole(text: string, min?: number) {
  const parts = text.split('#')
  let body = escape(parts[0])
  for (let i = 1; i < parts.length; i++) {
    if (!/[+-]$/.test(parts[i-1])) body += '[+]?'
    body += i === 1 && min !== undefined ? atLeast(min) : '[0-9]+'
    if (i !== 1 || min === undefined || Number.isInteger(min)) body += '(\\.[0-9]+)?'
    body += escape(parts[i])
  }
  return '^' + body + '$'
}

// A build has arbitrary equipment stats. Prefer starred patterns, then fit
// as many base names as possible using the same quoted OR and length limit.
export function buildShop(stars: {en:string;ko:string}[], names:string[], lang:Language) {
  const parts:string[] = [], omitted:string[] = []
  function add(pattern:string, label:string) {
    if(parts.includes(pattern))return
    if(!pattern || pattern.includes('"') || compose([...parts,pattern],[],'or').length>limit) omitted.push(label)
    else parts.push(pattern)
  }
  for(const row of stars) add(row[lang] ? row[lang].toLowerCase().split('#').map(escape).join('[+-]?[0-9.]+') : '',row[lang]||row.en)
  for(const name of names) add(escape(name),name)
  return {text:compose(parts,[],'or').text,omitted}
}

export function fragment(row: Modifier, lang: Language, min?: number) {
  if (row.en === 'Waystone (Tier #)') {
    const roll = min === undefined ? '\\d+' : atLeast(min)
    return lang === 'ko' ? `\\(${roll}등급\\)` : `\\(tier ${roll}\\)`
  }
  const short = lang === 'ko' ? row.koPattern : row.enPattern
  if (short && min === undefined) return short
  const main = whole(row[lang], min)
  return lang === 'ko' && row.koDB && row.koDB !== row.ko
    ? '(' + main + '|' + whole(row.koDB, min) + ')' : main
}

function combinations(n: number, k: number) {
  let count = 1
  for (let i = 1; i <= Math.min(k, n - k); i++) count = count * (n - i + 1) / i
  return Math.round(count)
}

// At least k of n terms means every subset of n-k+1 contains a match.
// Calculate length before expanding a potentially exponential expression.
export function compose(includes: string[], excludes: string[], mode: Mode, minimum = 1) {
  const n = includes.length
  const k = mode === 'and' ? n : mode === 'or' ? 1 : minimum
  if (n && (!Number.isInteger(k) || k < 1 || k > n)) return { text: '', length: 0, invalid: true }
  const width = n - k + 1
  const groups = n ? combinations(n, width) : 0
  const negative = excludes.length ? '"!' + excludes.join('|') + '"' : ''
  const length = (n ? includes.reduce((a, b) => a + b.length, 0) * combinations(n-1, width-1)
    + groups * (width + 2) - 1 : 0) + negative.length + Number(Boolean(n && negative))
  if (length > limit) return { text: '', length, invalid: false }
  const terms: string[] = []
  function visit(start: number, picked: string[]) {
    if (picked.length === width) {
      terms.push('"' + picked.join('|') + '"')
      return
    }
    for (let i = start; i <= n - width + picked.length; i++) visit(i + 1, [...picked, includes[i]])
  }
  if (n) visit(0, [])
  if (negative) terms.push(negative)
  return { text: terms.join(' '), length, invalid: false }
}

// OpenTradePage resolves this URL to the active edition, including automatic detection.
export function tradeSearch(category: Category, league: string, included: Modifier[], choices: Choices, mode: Mode, count: number) {
  const filters = included.filter(r => r.stat).map(r => ({id: r.stat, value: {min: choices[r.id].min}}))
  if (!league || !filters.length || (mode === 'count' && (!Number.isInteger(count) || count < 1 || count > filters.length))) return ''
  const group = mode === 'and' ? {type: 'and', filters} : {type: 'count', value: {min: mode === 'or' ? 1 : count}, filters}
  const type = {waystone: 'map.waystone', tablet: 'map.tablet', relic: 'sanctum.relic', core: ''}[category]
  const query = {
    query: {
      status: {option: 'online'},
      stats: [group],
      filters: type ? {type_filters: {filters: {category: {option: type}}}} : {},
    },
    sort: {price: 'asc'},
  }
  return 'https://www.pathofexile.com/trade2/search/poe2/' + encodeURIComponent(league) +
    '?q=' + encodeURIComponent(JSON.stringify(query))
}

export function dangerMatches(raw: string, itemClass: string, catalog: Modifier[], ids: string[], displayLines: string[] = []) {
  const header = raw.split(/\r?\n/, 1)[0].split(':').pop()?.trim() ?? ''
  const classes = [itemClass, header]
  const category = classes.some(s => /^(Waystones?|경로석)$/i.test(s)) ? 'waystone'
    : classes.some(s => /^(?:Precursor )?Tablets?$|^(?:선구자 )?서판$/i.test(s)) ? 'tablet' : ''
  if (!category) return []
  const lines = [...displayLines, raw].join('\n').replace(/\(-?\d+(?:\.\d+)?[-–—]-?\d+(?:\.\d+)?\)/g, '').split(/\r?\n/).map(s => s.trim())
  return catalog.filter(r => r.category === category && ids.includes(r.id)).flatMap(r => {
    const patterns = [r.en, r.ko, r.koDB ?? r.ko].map(s => new RegExp(whole(s), 'i'))
    const line = lines.find(s => patterns.some(p => p.test(s)))
    return line ? [line] : []
  })
}

// Rows a rebuild of the table merged into another row: in 0.2.1 PoE2DB's
// tablet pages listed "Area contains # additional …" and "Areas with Powerful
// Map Bosses contain # additional …" apart; the 1.0 pages have one row for
// both. Saved favourites and the danger list still name the old ids.
export const movedIds: Record<string, string> = {
  'tablet-264c5ac1a276': 'tablet-f6c976c6cce6',
  'tablet-82489c72a9fd': 'tablet-f6c976c6cce6',
  'tablet-4dea60c460ae': 'tablet-a7a25eae6caa',
  'tablet-992dae5eb8e0': 'tablet-a7a25eae6caa',
  'tablet-fe6da509ddf4': 'tablet-bdfc2bdf6b21',
  'tablet-7a7934aeac6c': 'tablet-bdfc2bdf6b21',
  'tablet-48b11af982b5': 'tablet-bf77bc344a96',
  'tablet-fe3f7864cdb3': 'tablet-bf77bc344a96',
}

// movedChoices carries a favourite's choices over to the rows in use. Of two
// old rows merged into one, the first one's choice is kept.
export function movedChoices(choices: Choices): Choices {
  const out: Choices = {}
  for (const [id, choice] of Object.entries(choices ?? {})) {
    const now = movedIds[id] ?? id
    if (!(now in out)) out[now] = choice
  }
  return out
}

// movedPreset is a saved favourite on the rows in use. "At least N of" counts
// the included rows: when two of them became one row, N cannot stay above
// the rows that are left, or the favourite would match nothing.
export function movedPreset<P extends { choices: Choices; count: number }>(preset: P): P {
  const choices = movedChoices(preset.choices)
  const included = Object.values(choices).filter(c => c.state === 'include').length
  return { ...preset, choices, count: Math.max(1, Math.min(preset.count, included || 1)) }
}
