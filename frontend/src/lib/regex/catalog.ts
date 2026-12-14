import modifiers from './modifiers.json'
import { movedChoices, movedIds } from './generator'
import type { Category, Choices, Language, Mode, Modifier } from './generator'

export let catalog: Modifier[] = modifiers
export async function loadPackModifiers() {
  const response = await fetch('/patch-data/modifiers.json')
  if (response.ok) {
    const data = await response.json()
    if (Array.isArray(data)) catalog = data
  }
}
export const dangerKey = 'openpoe2-overlay-kr.regex.danger.v1'
export const presetsKey = 'openpoe2-overlay-kr.regex.favourites.v1'
export interface Preset {
  name: string
  category: Category
  lang: Language
  mode: Mode
  count: number
  choices: Choices
}

export function readPresets(): Preset[] {
  return readArray<Preset>(presetsKey, []).map(p => ({ ...p, choices: movedChoices(p.choices) }))
}

export function readArray<T>(key: string, fallback: T[]): T[] {
  try {
    const value = JSON.parse(localStorage.getItem(key) ?? 'null')
    return Array.isArray(value) ? value : fallback
  } catch { return fallback }
}

export function dangerIds() {
  const defaults = [
    'Players have #% less Recovery Rate of Life and Energy Shield',
    'Monsters have #% increased Critical Hit Chance',
    'Monsters have #% increased Effectiveness',
  ]
  const ids = readArray(dangerKey, catalog.filter(r => defaults.includes(r.en)).map(r => r.id))
  return [...new Set(ids.map(id => movedIds[id] ?? id))]
}
