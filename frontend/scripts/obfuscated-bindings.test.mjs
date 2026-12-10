import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

// Obfuscated builds cannot resolve reflected Go method names from the webview.
for (const [component, qualifiedName] of [
  ['lib/PatchImage.svelte', 'poe2filter/internal/guides.Service.ReadPatchImage'],
]) {
  test(`${component} avoids reflected lookup of ${qualifiedName}`, () => {
    const source = readFileSync(new URL(`../src/${component}`, import.meta.url), 'utf8')
    assert.equal(source.includes(qualifiedName), false, `Use the generated binding for ${qualifiedName}`)
  })
}
