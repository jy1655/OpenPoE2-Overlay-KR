// Every locale must cover exactly the English keys: a typo in one table would
// otherwise fall back to English forever without anyone noticing.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', 'src', 'lib', 'locales')
const keys = (file) =>
  [...readFileSync(join(dir, file), 'utf8').matchAll(/^ {2}'([^']+)':/gm)].map((m) => m[1])

const en = keys('en.ts')
const enSet = new Set(en)
// Plural forms ("<key>.one", "<key>.few", "<key>.many") belong to a key English has.
const plural = /\.(one|few|many)$/
let bad = false

for (const file of ['tr.ts', 'zh.ts', 'ru.ts', 'ko.ts']) {
  const own = new Set(keys(file))
  // "<key>.one" is the English singular; languages without one leave it out.
  const missing = en.filter((k) => !own.has(k) && (file === 'ko.ts' || !k.endsWith('.one')))
  const unknown = [...own].filter((k) => !enSet.has(k) && (file === 'ko.ts' || !(plural.test(k) && enSet.has(k.replace(plural, '')))))
  if (missing.length) {
    console.error(`${file}: missing ${missing.length} key(s): ${missing.join(', ')}`)
    bad = true
  }
  if (unknown.length) {
    console.error(`${file}: unknown key(s) not in en.ts: ${unknown.join(', ')}`)
    bad = true
  }
}

if (bad) process.exit(1)
console.log(`locales ok (${en.length} keys)`)
