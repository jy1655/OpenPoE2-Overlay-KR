// The campaign guide's words: its notes come in English, Turkish and Korean,
// the other languages read the English (as does Korean where a text lacks it).
import { locale } from './i18n.svelte'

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
