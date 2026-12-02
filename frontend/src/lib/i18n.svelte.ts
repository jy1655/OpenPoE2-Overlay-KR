// Interface texts for the panel. The Go side has its own table for what it
// produces (status steps, tray, notifications); this one covers the UI chrome.
//
// Item, currency and filter keywords stay in English in every language: the
// filter matches items by their English names, so anything the user may type
// into a list keeps that spelling.
import { en } from './locales/en'
import { tr } from './locales/tr'
import { zh } from './locales/zh'
import { ru } from './locales/ru'

export type Lang = 'en' | 'tr' | 'zh-Hant' | 'ru'

const tables: Record<Lang, Record<string, string>> = { en, tr, 'zh-Hant': zh, ru }

const locales: Record<Lang, string> = { en: 'en-GB', tr: 'tr-TR', 'zh-Hant': 'zh-TW', ru: 'ru-RU' }

let lang = $state<Lang>('en')

/** Switches the active language; unknown values fall back to English. */
export function setLang(l: string) {
  lang = (l in tables ? l : 'en') as Lang
}

export function currentLang(): Lang {
  return lang
}

/** BCP-47 tag for Intl formatting (dates, clock). */
export function locale(): string {
  return locales[lang]
}

const pluralRules = new Map<Lang, Intl.PluralRules>()

/**
 * Plural suffix for n in the current language: "one", "few" or "many", or ""
 * for the bare key. Only these three are looked up, so a real key that happens
 * to end in ".other" or ".two" is never taken for a plural form.
 */
function pluralSuffix(n: number): string {
  let rules = pluralRules.get(lang)
  if (!rules) {
    rules = new Intl.PluralRules(locales[lang])
    pluralRules.set(lang, rules)
  }
  const c = rules.select(n)
  return c === 'one' || c === 'few' || c === 'many' ? c : ''
}

/**
 * Text for a key, with {0}, {1}… replaced by args. A missing key falls back to
 * English and then to the key itself, so a gap shows up as readable text.
 * When the first argument is a number, a "<key>.<category>" text of the current
 * language is used if there is one, the category being the language's plural
 * form of that number: "<key>.one" for "1 follower", and in Russian also
 * "<key>.few" (2–4, 22–24…) and "<key>.many" (5–20, 25…). The bare key is the
 * text for every other number; languages without plural forms (Turkish,
 * Chinese) simply don't define the suffixed keys.
 */
export function t(key: string, ...args: (string | number)[]): string {
  const n = args[0]
  const suffix = typeof n === 'number' ? pluralSuffix(n) : ''
  const form = suffix ? tables[lang][key + '.' + suffix] : undefined
  const s = form ?? tables[lang][key] ?? en[key] ?? key
  return args.length ? s.replace(/\{(\d+)\}/g, (m, i) => String(args[Number(i)] ?? m)) : s
}
