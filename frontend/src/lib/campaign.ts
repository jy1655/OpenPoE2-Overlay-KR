// The campaign guide's words: its notes come in English, Turkish and Korean,
// the other languages read the English (as does Korean where a text lacks it).
import { locale, t } from './i18n.svelte'

export function say(text: { en: string; tr: string; ko?: string }): string {
  const lang = locale()
  if (lang === 'tr-TR') return text.tr
  if (lang === 'ko-KR' && text.ko) return text.ko
  return text.en
}

// An area's name: the Korean client's own in Korean, else the English one.
export function areaName(area: { name: string; ko?: string }): string {
  return locale() === 'ko-KR' && area.ko ? area.ko : area.name
}

// Whether an area's name shows in English, for its lang attribute.
export function areaLang(area: { ko?: string }): string {
  return locale() === 'ko-KR' && area.ko ? 'ko' : 'en'
}

const MARKS: Record<string, string> = { must: '★', optional: '○', tip: '·', next: '→' }

export function noteMark(kind: string): string {
  return MARKS[kind] ?? '·'
}

// A map's biomes, in Korean where the Korean client's names are known.
export function biomes(map: { biomes?: string[] | null; biomesKo?: string[] | null }): string[] {
  return locale() === 'ko-KR' && map.biomesKo?.length ? map.biomesKo : (map.biomes ?? [])
}

// A damage type ("fire") in the interface's language.
export function damageLabel(kind: string): string {
  return t('atlas.dmg.' + kind)
}

// The resistances to bring against a boss: its elemental and chaos damage.
export function resists(boss: { damage?: string[] | null }): string[] {
  return (boss.damage ?? []).filter((d) => d !== 'physical')
}
