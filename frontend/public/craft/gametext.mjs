// Game text in the window's language. The craft data is English and stays
// so: the engine, the price check and the trade text read it. For display,
// data/i18n-<lang>.json gives the official texts by the same ids (modifier
// source_id, currency id, English base name); anything it lacks stays English,
// one entry at a time. Only Korean has such a file (build/craft/build_ko.py).

const range = /\((-?\d+(?:\.\d+)?)[—–](-?\d+(?:\.\d+)?)\)/g;
export const gameTextLangs = ['ko'];
let table = null;

/** Use a loaded i18n file, or English again with null. */
export function setGameText(data) { table = data && typeof data === 'object' ? data : null; }
export const gameText = () => table;

// A Korean text is built for the app's own row (build_ko.py keeps it only
// when it has the English text's numbers). A game-data pack newer than the
// app may change a row under the same source_id, so a text is used only while
// it still has the shown row's numbers, by the rule craft-ko.test.mjs checks
// the built file with: the same ranges, and every other English number, each
// with its sign and percent sign (Korean may have more numbers). Otherwise
// the text stays English; the affix name, which has no numbers, stays Korean.
const token = /[+-]?(?:\(-?\d+(?:\.\d+)?[—–]-?\d+(?:\.\d+)?\)|\d+(?:\.\d+)?)%?/g;
// build_data.py keeps a few internal stat lines ("local jewel effect base radius [150]") in jewel rows.
const internal = /^[a-z_ ]+\[[^\]]*\]$/;
const checked = new Map();
function sameNumbers(en, local) {
  const key = en + '\u0000' + local;
  let ok = checked.get(key);
  if (ok === undefined) {
    const shown = en.split('\n').filter(line => !internal.test(line.trim())).join('\n');
    const tokens = text => (text.match(token) || []).sort();
    const ranges = text => tokens(text).filter(t => t.includes('('));
    const left = tokens(local).filter(t => !t.includes('('));
    // A row that lost or gained a line is another row, whatever its numbers.
    ok = shown.split('\n').length === local.split('\n').length && ranges(shown).join() === ranges(local).join() &&
      tokens(shown).filter(t => !t.includes('(')).every(t => { const i = left.indexOf(t); if (i < 0) return false; left.splice(i, 1); return true; });
    checked.set(key, ok);
  }
  return ok;
}

function entry(row, page, from = table) {
  if (!from || !row?.source_id) return null;
  return from.pageMods?.[page]?.[row.source_id] || from.mods?.[row.source_id] || null;
}

// A row's Korean text when it has the row's numbers, else undefined.
function textOf(row, page, from = table) {
  const text = entry(row, page, from)?.[0];
  return typeof text === 'string' && typeof row.text === 'string' && !sameNumbers(row.text, text) ? undefined : text;
}

/**
 * A loaded i18n file's modifier texts for one page, whatever the window's
 * language: import.mjs reads a Korean client's affix names with it.
 */
export const localTexts = (data, page) => data ? {
  text: row => textOf(row, page, data) ?? row.text,
  name: row => entry(row, page, data)?.[1] ?? row.name,
} : null;
/** English names of a loaded file's base and class names, to read a copied item back. */
export const englishName = (data, kind, local) =>
  Object.entries(data?.[kind] || {}).find(([, value]) => value === local)?.[0] ?? null;

/** A modifier row's text with its ranges ("힘 +(5—8)"), English when untranslated. */
export const modText = (row, page) => textOf(row, page) ?? row.text;
/** A modifier row's affix name ("- 짐승"), English when untranslated. */
export const modName = (row, page) => entry(row, page)?.[1] ?? row.name;

/**
 * The positions of a translated text's ranges in the English row's ranges:
 * a translation may put them in another order, so each is found by its
 * numbers (a repeated range takes the next unused one).
 */
export function rangeOrder(row, text) {
  const used = new Set(), order = [];
  for (const [, min, max] of text.matchAll(range)) {
    const i = (row.ranges || []).findIndex((r, j) => !used.has(j) && r.min === Number(min) && r.max === Number(max));
    if (i >= 0) used.add(i);
    order.push(i);
  }
  return order;
}

// The rolled values written into a text: "41" (bare) or "41(39-42)" (with
// its range, as the advanced copy shows it).
function fill(mod, text, withRange) {
  const order = rangeOrder(mod, text);
  let n = 0;
  return text.replace(range, (all, min, max) => {
    const value = mod.values?.[order[n++]];
    if (value === undefined) return all;
    return !withRange ? String(value) : min === max ? String(value) : `${value}(${min}-${max})`;
  }).replace(/<br\s*\/?\s*>/gi, '\n');
}

/**
 * A modifier on the item as the game prints it, in the window's language, or
 * null when it has no translation (the caller shows the English text).
 * `original` is the row a catalyst raised (augmentedMod) when it changed the
 * text itself ("+3 to Level of all Skills"); its translation gets the new
 * number in place of the old one.
 */
export function rolledLocal(mod, page, { withRange = false, original = null } = {}) {
  // A fixed skill level scaled by corruption or Sanctify keeps the table's
  // wording beside its own (corrupt.mjs): that row is its original.
  const tableText = (original || mod).tableText;
  if (tableText && tableText !== (original || mod).text) original = { ...(original || mod), text: tableText };
  const source = original || mod;
  const text = textOf(source, page);
  if (!text) return null;
  if (original && original.text !== mod.text) {
    const from = /-?\d+(?:\.\d+)?/.exec(original.text)?.[0], to = /-?\d+(?:\.\d+)?/.exec(mod.text)?.[0];
    if (!from || !to) return null;
    const at = new RegExp(`(^|[^\\d.])${from.replace('.', '\\.')}(?![\\d.])`);
    return at.test(text) ? text.replace(at, `$1${to}`) : null;
  }
  return fill(mod, text, withRange);
}

/** A currency, omen, essence, bone, rune, catalyst or infuser by its craft id. */
export const currencyName = (id, fallback) => table?.currencies?.[id] ?? fallback;
/** A base type by its English name. */
export const baseName = name => table?.bases?.[name] ?? name;
/** An item class line ("Gloves" -> "장갑"). */
export const className = itemClass => table?.classes?.[itemClass] ?? itemClass;
/** A defence type (str, dex_int ...) or jewel base; null when untranslated. */
export const variantLocal = attr => table?.variants?.[attr] ?? null;
/** A modifier pool's name; null when untranslated. */
export const poolName = pool => table?.pools?.[pool] ?? null;
/** A rune's stat line and its pool label. */
export const runeText = (id, rune) => table?.runes?.[id]?.text ?? rune.text;
export const runeLabel = (id, rune) => table?.runes?.[id]?.label ?? rune.label;
/** One of the item card's fixed words (QUALITY, ARMOUR, Prefix ...); fallback when untranslated. */
export const word = (key, fallback) => table?.words?.[key] ?? fallback;
