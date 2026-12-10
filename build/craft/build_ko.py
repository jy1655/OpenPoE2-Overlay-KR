"""Build the craft window's Korean game texts (Python stdlib only).

The craft data stays English (build_data.py); this writes one extra file,
frontend/public/craft/data/i18n-ko.json, keyed by the ids that data uses:

  mods        source_id -> [Korean text, Korean affix name], for every
              modifier row of every page (a few ids whose English text differs
              between pages are under pageMods.<page> instead)
  currencies  craft currency id (currency-rules, special-currencies, runes,
              catalysts, infusers) -> official Korean name
  bases       English base name -> Korean base name
  runes, classes, variants, pools, words: the other game words on screen

Sources, in order of preference: the Korean trade site's static data
(poe.kakaogames.com, the names the Korean client prints) for currencies,
essences, omens, runes and rune texts; PoE2DB's Korean pages
(https://poe2db.tw/kr/<page>) for modifier texts and affix names, matched to
the English rows through PoE2DB's English pages fetched at the same time (the
two editions list the same rows in the same order); the game-language table
internal/overlay/data/locale/ko.json (Exiled Exchange 2's game strings) for
base names, checked against the Korean trade site's base list, and the item
card's fixed words.

    python build/craft/scrape_poe2db.py --lang us --pages-only --pages <manifest scope> --output %TEMP%/openpoe2-overlay-kr-craft-kr/us
    python build/craft/scrape_poe2db.py --lang kr --pages <manifest scope> --output %TEMP%/openpoe2-overlay-kr-craft-kr/kr
    python build/craft/scrape_poe2db.py --lang kr --pages --trade-data --output %TEMP%/openpoe2-overlay-kr-craft-kr/trade
    python build/craft/build_ko.py --us %TEMP%/openpoe2-overlay-kr-craft-kr/us --kr %TEMP%/openpoe2-overlay-kr-craft-kr/kr \
        --trade %TEMP%/openpoe2-overlay-kr-craft-kr/trade

Rows it cannot translate keep English in the window (one entry at a time);
they are listed in the summary it prints. A Korean text is used only when its
numbers are the English text's numbers.
"""
import argparse
import collections
import datetime
import html
import json
import pathlib
import re

ROOT = pathlib.Path(__file__).resolve().parents[2]
OUT = ROOT / 'frontend' / 'public' / 'craft' / 'data'
LOCALE = ROOT / 'internal' / 'overlay' / 'data' / 'locale' / 'ko.json'
# build_data.py drops these internal stat lines from jewel liquid rows.
INTERNAL_LINE = re.compile(r'[a-z_ ]+\[[^\]]*\]')
NUMBER = re.compile(r'-?\d+(?:\.\d+)?')
RANGE = re.compile(r'\((-?\d+(?:\.\d+)?)[—–](-?\d+(?:\.\d+)?)\)')
SIDES = {'접두어': 'Prefix', '접미어': 'Suffix'}


def read(path):
    return json.loads(pathlib.Path(path).read_text(encoding='utf-8-sig'))


def write(path, value):
    text = json.dumps(value, ensure_ascii=False, separators=(',', ':'), sort_keys=True)
    pathlib.Path(path).write_bytes((text + '\n').encode('utf-8'))


def plain(markup):
    return re.sub(r'\s+', ' ', re.sub('<[^>]+>', '', markup or '')).strip()


# A number as the line shows it: sign, range or value, percent.
TOKEN = re.compile(r'[+-]?(?:\(-?\d+(?:\.\d+)?[\u2014\u2013]-?\d+(?:\.\d+)?\)|\d+(?:\.\d+)?)%?')


def numbers(text):
    """The ranges and the other numbers of a text, order left out: Korean puts
    the value after the stat ("힘 +(5—8)")."""
    ranges = sorted(RANGE.findall(text))
    rest = sorted(NUMBER.findall(RANGE.sub(' ', text)))
    return ranges, rest


def tokens(text):
    """The ranges, and the other numbers, each with its sign and percent sign,
    order left out (frontend/scripts/craft-ko.test.mjs checks the same)."""
    found = TOKEN.findall(text)
    return sorted(t for t in found if '(' in t), sorted(t for t in found if '(' not in t)


def clean(text):
    return '\n'.join(line for line in text.split('\n') if not INTERNAL_LINE.fullmatch(line.strip()))


def same_numbers(en, ko):
    """The same ranges, and every other English number in the Korean text.
    Korean writes some numbers English puts in words ("an additional" ->
    "1회 추가", "Recently" -> "최근 4초 이내"), so it may have more."""
    (en_ranges, en_rest), (ko_ranges, ko_rest) = tokens(en), tokens(ko)
    rest = collections.Counter(ko_rest)
    rest.subtract(en_rest)
    return en_ranges == ko_ranges and min(rest.values(), default=0) >= 0


def row_key(row):
    return (row['pool'], tuple(row['families']), row['required_ilvl'])


def mod_texts(out_dir, pages, us_dir, kr_dir):
    """source_id -> (text, name) per page, and the rows left English."""
    per_page, gaps, fuzzy = {}, [], []
    for page in pages:
        built = read(out_dir / f'{page}.mods.json')
        us, kr = read(us_dir / f'{page}.mods.json')['mods'], read(kr_dir / f'{page}.mods.json')['mods']
        # The ids are no help here (some are language-specific hover hashes,
        # rows without one get a content hash): each pair must have the same
        # pool, family and level. A pair whose numbers differ is caught below.
        aligned = len(us) == len(kr) and all(row_key(a) == row_key(b) for a, b in zip(us, kr))
        if not aligned:
            raise SystemExit(f'{page}: the English and Korean pages list different rows; fetch them again together')
        pairs = collections.defaultdict(list)
        for a, b in zip(us, kr):
            pairs[row_key(a)].append((a, b))
        by_numbers = collections.defaultdict(list)
        for b in kr:
            by_numbers[row_key(b) + (repr(numbers(clean(b['text']))),)].append(b)
        out = per_page[page] = {}
        for row in built['mods']:
            key = row_key(row)
            text = clean(row['text'])
            # The English row as PoE2DB lists it now: same pool, family, level,
            # text and name. Its Korean twin sits at the same position.
            found = {(clean(b['text']), plain(b['name'])) for a, b in pairs.get(key, [])
                     if clean(a['text']) == text and plain(a['name']) == row['name']}
            if not found:
                # The same lines in another order: the Korean lines follow
                # the order of the craft data's English lines.
                want = text.split('\n')
                for a, b in pairs.get(key, []):
                    have, local = clean(a['text']).split('\n'), clean(b['text']).split('\n')
                    if (plain(a['name']) == row['name'] and sorted(have) == sorted(want)
                            and len(set(have)) == len(have) == len(local)):
                        found.add(('\n'.join(local[have.index(line)] for line in want), plain(b['name'])))
            if not found:
                # The page changed since the English data was built: accept a
                # row with the same family, level and numbers if all such rows
                # read the same in Korean.
                found = {(clean(b['text']), plain(b['name']))
                         for b in by_numbers.get(key + (repr(numbers(text)),), [])}
                if len({t for t, _ in found}) == 1:
                    fuzzy.append((page, row['source_id'], text))
                else:
                    found = set()
            texts = {t for t, _ in found}
            if len(texts) != 1:
                gaps.append((page, row['source_id'], text, 'ambiguous' if texts else 'missing'))
                continue
            ko = texts.pop()
            if not same_numbers(text, ko):
                gaps.append((page, row['source_id'], text, 'numbers differ: ' + ko))
                continue
            names = sorted({n for t, n in found})
            out[row['source_id']] = [ko, names[0]]
    return per_page, gaps, fuzzy


def split_shared(out_dir, per_page):
    """Ids that read the same on every page go to mods; the rest by page."""
    seen = collections.defaultdict(set)
    for page, rows in per_page.items():
        for sid, value in rows.items():
            seen[sid].add(tuple(value))
    english = collections.defaultdict(set)
    for page in per_page:
        for row in read(out_dir / f'{page}.mods.json')['mods']:
            english[row['source_id']].add((row['text'], row['name']))
    shared, by_page = {}, {}
    for page, rows in per_page.items():
        for sid, value in rows.items():
            if len(seen[sid]) == 1 and len(english[sid]) == 1:
                shared[sid] = value
            else:
                by_page.setdefault(page, {})[sid] = value
    return shared, by_page


def trade_names(trade_dir):
    """English name -> Korean name, and trade id -> Korean name."""
    kr = read(trade_dir / 'trade-static.kr.json')['result']
    en = read(trade_dir / 'trade-static.en.json')['result']
    by_id = {e['id']: e['text'] for g in kr for e in g['entries'] if e.get('text')}
    by_name = {}
    for g in en:
        for e in g['entries']:
            if e.get('text') and e['id'] in by_id:
                by_name.setdefault(e['text'], by_id[e['id']])
    return by_id, by_name


# Craft ids whose trade id and English name differ from PoE2DB's.
TRADE_IDS = {'omen-of-the-putrefaction': 'omen-of-putrefaction'}


def currencies(out_dir, by_id, by_name, special):
    """Craft currency id -> Korean name: by the trade id when the craft uses
    the trade site's id, otherwise by the English name."""
    rules = read(out_dir / 'currency-rules.source.json')
    out, gaps = {}, []
    wanted = {**{k: v['name'] for k, v in rules.items()},
              **{k: v['name'] for k, v in special['rules'].items()},
              **{k: v['name'] for k, v in special['runes'].items()}}
    # app.mjs renames these two (PoE2DB's names are wrong).
    wanted['greater-orb-of-augmentation'] = 'Greater Orb of Augmentation'
    wanted['vaal-orb'] = 'Vaal Orb'
    for key, name in sorted(wanted.items()):
        ko = by_name.get(name) or by_id.get(key) or by_id.get(TRADE_IDS.get(key, ''))
        if ko:
            out[key] = ko
        else:
            gaps.append((key, name))
    # Catalysts and Vaal infusers are defined in catalyst.mjs / infuser.mjs
    # with the trade site's ids.
    for key, ko in by_id.items():
        if key.endswith(('-catalyst', '-infuser')):
            out.setdefault(key, ko)
    return out, gaps


def stat_texts(trade_dir):
    """English stat text -> Korean, from the trade site's stat lists."""
    kr = {e['id']: e['text'] for g in read(trade_dir / 'trade-stats.kr.json')['result'] for e in g['entries']}
    out = {}
    for g in read(trade_dir / 'trade-stats.en.json')['result']:
        for e in g['entries']:
            if e['id'] in kr:
                out.setdefault(e['text'], kr[e['id']])
    return out


BASE_LINK = re.compile(r'<a class="whiteitem [^"]*"[^>]*href="([^"#?]+)">([^<]+)</a>')


def page_bases(raw_dir):
    """PoE2DB link -> base name, from the base lists on the modifier pages."""
    out = {}
    for path in sorted(raw_dir.glob('*.html')):
        for slug, name in BASE_LINK.findall(path.read_text(encoding='utf-8')):
            out.setdefault(slug, html.unescape(name).strip())
    return out


def bases(out_dir, trade_dir, us_dir, kr_dir):
    """English base name -> Korean, for every base the craft lists: PoE2DB's
    Korean name of the same base page (the English and Korean modifier pages
    list the bases with the same links), else the game string in the locale
    table. A name the Korean trade site does not list is counted as unverified."""
    english = {}
    for slug, name in page_bases(us_dir / 'raw').items():
        english.setdefault(name, slug)
    korean = page_bases(kr_dir / 'raw')
    table = {en: ko for ko, en, _ in read(LOCALE)['names']['item']}
    official = {e['type'] for g in read(trade_dir / 'trade-items.kr.json')['result'] for e in g['entries']}
    wanted = sorted({b['name'] for entries in read(out_dir / 'bases.json')['pages'].values() for b in entries})
    out, gaps, unverified = {}, [], []
    for name in wanted:
        candidates = [korean.get(english.get(name, '')), table.get(name)]
        ko = next((c for c in candidates if c and c in official), None) or next((c for c in candidates if c), None)
        if not ko or not re.search('[\uac00-\ud7a3]', ko):
            gaps.append((name, ko or ''))
            continue
        out[name] = ko
        if ko not in official:
            unverified.append((name, ko))
    return out, gaps, unverified


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--us', type=pathlib.Path, required=True, help='scrape_poe2db.py --lang us output')
    parser.add_argument('--kr', type=pathlib.Path, required=True, help='scrape_poe2db.py --lang kr output')
    parser.add_argument('--trade', type=pathlib.Path, required=True, help='scrape_poe2db.py --trade-data output')
    parser.add_argument('--out', type=pathlib.Path, default=OUT, help='built craft data directory to localize')
    parser.add_argument('--gaps', type=pathlib.Path,
                        help='untranslated ids output (beside a custom --out)')
    args = parser.parse_args()
    out_dir = args.out
    manifest = read(out_dir / 'manifest.json')
    pages = manifest['scope']
    per_page, mod_gaps, fuzzy = mod_texts(out_dir, pages, args.us, args.kr)
    shared, by_page = split_shared(out_dir, per_page)
    by_id, by_name = trade_names(args.trade)
    special = read(out_dir / 'special-currencies.json')
    names, currency_gaps = currencies(out_dir, by_id, by_name, special)
    base_names, base_gaps, base_unverified = bases(out_dir, args.trade, args.us, args.kr)
    stats = stat_texts(args.trade)
    locale = read(LOCALE)['texts']
    word = lambda key: locale[key][1].strip().rstrip(':').strip()

    runes = {}
    for key, rune in special['runes'].items():
        # "+1 Suffix Modifier allowed" is the stat "# Suffix Modifier allowed".
        amount = re.search(r'[+-]?\d+', rune['text'])
        template = re.sub(r'[+-]?\d+', '#', rune['text'], count=1)
        text = stats.get(rune['text']) or (stats.get(template, '').replace('#', amount[0], 1) if amount else '')
        if text:
            entry = {'text': text}
            if rune.get('label'):
                entry['label'] = re.sub(r'\s*속성 부여 가능$', '', text)
            runes[key] = entry
    classes, variants = {}, {}
    for cls in read(out_dir / 'classes.json')['classes']:
        page = cls['variants'][0]['page']
        if cls['id'] == 'jewel':
            # The trade site's item category label ("주얼").
            label = next((g.get('label') for g in read(args.trade / 'trade-items.kr.json')['result']
                          if g['id'] == 'jewel'), None)
            if label:
                classes[cls['itemClass']] = label
            for v in cls['variants']:
                variants[v['attr']] = base_names.get(v['attr'], v['attr'])
            continue
        title = plain(read(args.kr / f'{page}.source.json')['baseitem']['link_name'])
        if title:
            classes[cls['itemClass']] = title
    variants.update({'str': word('ARMOUR'), 'dex': word('EVASION'), 'int': word('ENERGY_SHIELD')})
    for pair in ('str_dex', 'str_int', 'dex_int'):
        a, b = pair.split('_')
        variants[pair] = f'{variants[a]} / {variants[b]}'
    config = read(args.kr / f'{pages[0]}.source.json')['config']
    pools = {pool: plain(config[pool]['title']) for pool in ('essence', 'desecrated', 'corrupted')}
    pools['perfect_essence'] = '완벽한 ' + pools['essence']
    words = {key: word(key) for key in (
        'QUALITY', 'BLOCK_CHANCE', 'ARMOUR', 'EVASION', 'ENERGY_SHIELD', 'PHYSICAL_DAMAGE', 'FIRE_DAMAGE',
        'COLD_DAMAGE', 'LIGHTNING_DAMAGE', 'CRIT_CHANCE', 'ATTACK_SPEED', 'SOCKETS', 'ITEM_LEVEL', 'CORRUPTED',
        'SANCTIFIED', 'RARITY', 'RARITY_NORMAL', 'RARITY_MAGIC', 'RARITY_RARE', 'FRACTURED_MODIFIER',
        'DESECRATED_MODIFIER', 'CRAFTED_MODIFIER', 'ENCHANT_MODIFIER')}
    gen = read(args.kr / f'{pages[0]}.source.json')['gen']
    words.update({'Prefix': gen['1'], 'Suffix': gen['2']})
    for side, stat in (('Prefix', '# Prefix Modifier allowed'), ('Suffix', '# Suffix Modifier allowed')):
        if stats.get(stat):
            words[f'{side}Allowed'] = stats[stat]
    # Tier rows of the orb list ("Greater · II"): the words the Korean names use.
    for tier, key, plain_key in (('II', 'greater-chaos-orb', 'chaos'), ('III', 'perfect-chaos-orb', 'chaos')):
        if names.get(key) and names.get(plain_key) and names[key].endswith(names[plain_key]):
            words[f'tier{tier}'] = names[key][:-len(names[plain_key])].strip()

    now = datetime.datetime.now(datetime.timezone.utc).isoformat()
    kr_manifest = read(args.kr / 'manifest.json')
    us_manifest = read(args.us / 'manifest.json')
    trade_manifest = read(args.trade / 'manifest.json')
    write(out_dir / 'i18n-ko.json', {
        'lang': 'ko', 'generated_at': now,
        'source': 'PoE2DB Korean pages (https://poe2db.tw/kr/, CC BY-NC-SA 3.0), poe.kakaogames.com trade data, '
                  'Exiled Exchange 2 game strings (MIT); see manifest.json "ko"',
        'mods': shared, 'pageMods': by_page, 'currencies': names, 'bases': base_names, 'runes': runes,
        'classes': classes, 'variants': variants, 'pools': pools, 'words': words,
    })
    manifest['ko'] = {
        'file': 'i18n-ko.json', 'built_at_utc': now,
        'kr_fetched_at_utc': kr_manifest['fetched_at_utc'],
        'us_fetched_at_utc': us_manifest['fetched_at_utc'],
        'trade_fetched_at_utc': trade_manifest['fetched_at_utc'],
        'note': 'Korean modifier texts come from the Korean pages; the English pages fetched with them only '
                'pair each Korean row with the English row of the craft data.',
        'sources': [s for m in (kr_manifest, us_manifest, trade_manifest) for s in m['sources']
                    if 'ModsView' not in s['url'] and 'ModsCurrency' not in s['url']],
        'base_names': 'the Korean pages\' base lists, else ' + f'{LOCALE.relative_to(ROOT).as_posix()} (Exiled Exchange 2, MIT); '
                      'the name https://poe.kakaogames.com/api/trade2/data/items lists is preferred',
        'gaps': {'mods': len({g[1] for g in mod_gaps}), 'currencies': len(currency_gaps), 'bases': len(base_gaps)},
    }
    write_manifest(out_dir, manifest)
    # The known gaps, for the test that every id has a Korean text or is listed.
    gaps_text = json.dumps({
        'note': 'Written by build_ko.py: craft data ids without a Korean text (shown in English).',
        'mods': sorted({(page, sid, text) for page, sid, text, _ in mod_gaps}),
        'currencies': sorted(key for key, _ in currency_gaps),
        'bases': sorted(name for name, _ in base_gaps),
    }, ensure_ascii=False, indent=1)
    gaps_dir = pathlib.Path(__file__).parent if out_dir.resolve() == OUT else out_dir.parent
    (args.gaps or gaps_dir / 'ko-gaps.json').write_bytes((gaps_text + '\n').encode('utf-8'))
    total = len({r['source_id'] for p in pages for r in read(out_dir / f'{p}.mods.json')['mods']})
    done = len(set(shared) | {sid for rows in by_page.values() for sid in rows})
    print(json.dumps({
        'mods': f'{done}/{total} ids ({len(fuzzy)} matched by numbers only)', 'mod_gaps': len({g[1] for g in mod_gaps}),
        'currencies': len(names), 'currency_gaps': currency_gaps, 'bases': len(base_names), 'base_gaps': base_gaps,
        'bases_not_on_trade_site': base_unverified,
        'runes': len(runes), 'classes': len(classes),
    }, ensure_ascii=False, indent=1))
    for page, sid, text, why in mod_gaps:
        print(f'gap {page} {sid[:16]} {text!r}: {why}')


def write_manifest(out_dir, manifest):
    # manifest.json is written compact, as build_data.py does.
    text = json.dumps(manifest, ensure_ascii=False, separators=(',', ':'))
    (out_dir / 'manifest.json').write_bytes((text + '\n').encode('utf-8'))


if __name__ == '__main__':
    main()
