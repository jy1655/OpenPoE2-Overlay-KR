import modifiers from './modifiers.json'
import type { Category, Choices, Language, Mode, Modifier } from './generator'

export const catalog: Modifier[] = modifiers
export const dangerKey = 'openpoe2.regex.danger.v1'
export const presetsKey = 'openpoe2.regex.favourites.v1'
export interface Preset {
  name: string
  category: Category
  lang: Language
  mode: Mode
  count: number
  choices: Choices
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
  return readArray(dangerKey, catalog.filter(r => defaults.includes(r.en)).map(r => r.id))
}
