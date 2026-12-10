// Compare feature files with each other and with the tables Vite actually ships.
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

const locales = new URL('../src/lib/locales/', import.meta.url)
const fixtures = new URL('./fixtures/locales/', import.meta.url)
const languages = ['en', 'ko', 'ru', 'tr', 'zh']
const groups = readdirSync(locales, { withFileTypes: true }).filter(entry => entry.isDirectory())
const expected = Object.fromEntries(languages.map(lang => [lang, {}]))

function checkParity(name, tables) {
  const english = Object.keys(tables.en)
  const plural = /\.(one|few|many)$/
  for (const lang of languages) {
    const own = tables[lang]
    for (const key of english) {
      if (lang !== 'ko' && key.endsWith('.one')) continue
      assert.ok(Object.hasOwn(own, key), `${name}/${lang}: missing ${key}`)
    }
    for (const key of Object.keys(own)) {
      if (lang !== 'ko' && plural.test(key) && Object.hasOwn(tables.en, key.replace(plural, ''))) continue
      assert.ok(Object.hasOwn(tables.en, key), `${name}/${lang}: unknown key ${key}`)
    }
  }
}

// Refresh only the named feature after an intentional translation change.
const [, , option, feature] = process.argv
const refresh = option === '--update' && groups.some(group => group.name === feature)
assert.ok(process.argv.length === 2 || (refresh && process.argv.length === 4), 'Usage: check-locales.mjs [--update <feature>]')
const snapshots = new Set(readdirSync(fixtures))
if (refresh) snapshots.add(feature + '.json')
let updatedSnapshot
assert.deepEqual(groups.map(group => group.name + '.json').sort(), [...snapshots].sort(),
  'Feature folders must match golden snapshots')
for (const group of groups) {
  const tables = {}
  const hashes = {}
  for (const lang of languages) {
    const { default: messages } = await import(new URL(`${group.name}/${lang}.ts`, locales))
    tables[lang] = messages
    for (const key of Object.keys(messages)) {
      assert.ok(!Object.hasOwn(expected[lang], key), `${group.name}/${lang}: duplicate key ${key}`)
      expected[lang][key] = messages[key]
    }
  }
  checkParity(group.name, tables)
  for (const lang of languages) {
    // Snapshots hash JSON objects in sorted key order, independent of source formatting.
    const messages = tables[lang]
    const json = JSON.stringify(messages, Object.keys(messages).sort())
    hashes[lang] = createHash('sha256').update(json).digest('hex')
  }
  if (refresh && feature === group.name) {
    updatedSnapshot = hashes
  } else {
    const golden = JSON.parse(readFileSync(new URL(group.name + '.json', fixtures), 'utf8'))
    assert.deepEqual(hashes, golden, `${group.name}: translations differ from golden snapshot`)
  }
}

const server = await createServer({
  configFile: false,
  root: fileURLToPath(new URL('../', import.meta.url)),
  server: { middlewareMode: true, hmr: false, watch: null, ws: false },
})
try {
  const assembled = await server.ssrLoadModule('/src/lib/locales/index.ts')
  checkParity('assembled', assembled)
  for (const lang of languages) {
    assert.deepEqual(assembled[lang], expected[lang], `Incorrect assembled table for ${lang}`)
  }
} finally {
  await server.close()
}
if (updatedSnapshot) {
  writeFileSync(new URL(feature + '.json', fixtures), JSON.stringify(updatedSnapshot, null, 2) + '\n')
}
console.log(`locales ok (${groups.length} groups, ${languages.map(lang => lang + '=' + Object.keys(expected[lang]).length).join(', ')})`)
