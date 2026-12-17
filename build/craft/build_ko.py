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
two editions list the same rows in the same order) by pool, family, level,
English text and affix name: the craft data's ids (game file ids since 1.0)
never equal PoE2DB's. A row PoE2DB lists with other words, or a page PoE2DB
does not have, takes the Korean wording of PoE2DB rows whose English reads
the same apart from the numbers; a modifier PoE2DB does not list takes the
Korean trade site's stat texts (see mod_texts). The game-language table
internal/overlay/data/locale/ko.json (Exiled Exchange 2's game strings) and
PoE2DB's Korean base lists give base names, checked against the Korean trade
site's base list; the table also gives the item card's fixed words.

<pages> are the pages classes.json lists that PoE2DB has (1.0's shield
classes have no modifier page there: their item list pages are fetched
instead, for the class titles and base names):

    python build/craft/scrape_poe2db.py --lang us --pages-only --pages <pages> --item-pages Tower_Shields Targes Crest_Shields --output %TEMP%/openpoe2-overlay-kr-craft-kr/us
    python build/craft/scrape_poe2db.py --lang kr --pages <pages> --item-pages Tower_Shields Targes Crest_Shields --output %TEMP%/openpoe2-overlay-kr-craft-kr/kr
    python build/craft/scrape_poe2db.py --lang kr --pages --trade-data --output %TEMP%/openpoe2-overlay-kr-craft-kr/trade
    python build/craft/build_ko.py --us %TEMP%/openpoe2-overlay-kr-craft-kr/us --kr %TEMP%/openpoe2-overlay-kr-craft-kr/kr \
        --trade %TEMP%/openpoe2-overlay-kr-craft-kr/trade

Rows it cannot translate keep English in the window (one entry at a time);
they are listed in the summary it prints and in ko-gaps.json. A Korean text
is used only when its numbers are the English text's numbers.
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


# The value of a number as a line shows it, without its sign and percent sign:
# a range or a plain number.
VALUE = re.compile(r'\(-?\d+(?:\.\d+)?[—–]-?\d+(?:\.\d+)?\)|\d+(?:\.\d+)?')


def wording(text):
    """A text with its values taken out, and the values in order."""
    return VALUE.sub('\x00', text), VALUE.findall(text)


def korean_wording(en, ko):
    """The Korean text of a pair with each English value replaced by its
    position ("{0}"), or None when the values do not pair one to one. Korean
    numbers English writes in words stay as they are."""
    _, values = wording(en)
    if len(set(values)) != len(values):
        return None
    found = [m for m in VALUE.finditer(ko)]
    out, last = [], 0
    for m in found:
        out.append(ko[last:m.start()].replace('{', '{{').replace('}', '}}'))
        if m[0] in values:
            if sum(1 for x in found if x[0] == m[0]) != 1:
                return None
            out.append('{%d}' % values.index(m[0]))
        else:
            out.append(m[0])
        last = m.end()
    out.append(ko[last:].replace('{', '{{').replace('}', '}}'))
    template = ''.join(out)
    if any('{%d}' % i not in template for i in range(len(values))):
        return None
    return template


HANGUL = re.compile('[\uac00-\ud7a3]')


def trade_lines(trade_dir):
    """English stat line -> Korean lines, from the explicit and desecrated
    stat lists of the trade sites ("#" stands for a value)."""
    kr = {e['id']: e['text'] for g in read(trade_dir / 'trade-stats.kr.json')['result'] for e in g['entries']}
    out = collections.defaultdict(set)
    for g in read(trade_dir / 'trade-stats.en.json')['result']:
        if g['id'] in ('explicit', 'desecrated'):
            for e in g['entries']:
                if e['id'] in kr:
                    out[e['text']].add(kr[e['id']])
    return out


def trade_text(text, lines):
    """The Korean text of an English modifier text, line by line from the
    trade sites' stat texts, or None. A line is used when its English reads
    the same as one stat text, as it is or with its one value as "#", and
    that stat text has one Korean text, in Korean: with two values the
    Korean order is not known."""
    out = []
    for line in text.split('\n'):
        values = VALUE.findall(line)
        korean = lines.get(line)
        if korean is None and len(values) == 1:
            korean = {k.replace('#', values[0], 1) for k in lines.get(VALUE.sub('#', line), ()) if k.count('#') == 1}
        if not korean or len(korean) != 1 or not HANGUL.search(next(iter(korean))):
            return None
        out.append(next(iter(korean)))
    return '\n'.join(out)


RANGE = re.compile(r'\((\d+(?:\.\d+)?)([\u2014\u2013])(\d+(?:\.\d+)?)\)')


def ascending(text):
    """The text with every range from its smaller number: since 1.0.0c PoE2DB's
    English pages print "(40-36)% reduced", its Korean pages and the craft
    tables "(36-40)%"."""
    return RANGE.sub(lambda m: m[0] if float(m[1]) <= float(m[3]) else f'({m[3]}{m[2]}{m[1]})', text)


def outdated(en, ko):
    """A Korean text from before its English one changed: PoE2DB's Korean page
    has none of its own yet, or the two go in opposite directions."""
    words = set(re.findall('[a-z]+', en.lower()))
    return (not all(HANGUL.search(line) for line in ko.split('\n'))
            or ('reduced' in words and 'increased' not in words and '증가' in ko and '감소' not in ko)
            or ('increased' in words and 'reduced' not in words and '감소' in ko and '증가' not in ko))


def same_pools(page, us, kr):
    """The two editions' rows of the pools both list alike, position by
    position. PoE2DB updates the English pages first after a patch: a pool
    with new rows there (1.0.0c's essences for traps) has no Korean twin yet,
    and its rows take the wording of the same rows on other pages."""
    us, kr = ([{**r, 'text': ascending(r['text'])} for r in rows] for rows in (us, kr))
    out = [], []
    for pool in dict.fromkeys(r['pool'] for r in us + kr):
        a, b = ([r for r in rows if r['pool'] == pool] for rows in (us, kr))
        if [row_key(r) for r in a] == [row_key(r) for r in b]:
            out[0].extend(a)
            out[1].extend(b)
        else:
            print(f'{page}: the {pool} rows differ between the English and Korean pages ({len(a)} and {len(b)})')
    return out


def mod_texts(out_dir, pages, us_dir, kr_dir, lines):
    """source_id -> (text, name) per page, the rows left English, and the rows
    whose Korean text came from another row with the same English wording or
    from the trade sites' stat texts (with how).

    The craft data's rows come from the game files (1.0) and PoE2DB's from its
    own pages, so the ids never pair: a row is matched by pool, family, level,
    English text and affix name. PoE2DB still lists some rows with their
    previous wording (essences that became one row per attribute or defence,
    desecrated rows it does not list yet); such a row takes the Korean wording
    of a PoE2DB row, on any page, whose English text reads the same apart
    from its numbers, with the row's own numbers put in, and the Korean affix
    name of a PoE2DB row with the same English name. A page PoE2DB does not
    have is matched that way only. A modifier PoE2DB does not list at all
    (new in 1.0) takes the Korean trade site's stat texts (trade_text). The
    affix name is then PoE2DB's Korean name of the same English name, else the
    English name (the Korean trade data has no affix names)."""
    per_page, gaps, borrowed = {}, [], []
    loaded = {}
    wordings = collections.defaultdict(set)
    names = collections.defaultdict(set)
    for page in pages:
        if not (us_dir / f'{page}.mods.json').exists() and not (kr_dir / f'{page}.mods.json').exists():
            # PoE2DB has no modifier page for this class (1.0's shields):
            # every row takes the wording of the same rows on other pages.
            loaded[page] = [], []
            continue
        us, kr = read(us_dir / f'{page}.mods.json')['mods'], read(kr_dir / f'{page}.mods.json')['mods']
        us, kr = loaded[page] = same_pools(page, us, kr)
        for a, b in zip(us, kr):
            if row_key(a) != row_key(b):
                continue
            en, ko = clean(a['text']), clean(b['text'])
            if same_numbers(en, ko):
                wordings[wording(en)[0]].add(korean_wording(en, ko))
            if HANGUL.search(plain(b['name'])):
                names[plain(a['name'])].add(plain(b['name']))
    for page in pages:
        built = read(out_dir / f'{page}.mods.json')
        us, kr = loaded[page]
        # Each pair has the same pool, family and level (same_pools). A pair
        # whose numbers differ is caught below.
        pairs = collections.defaultdict(list)
        for a, b in zip(us, kr):
            pairs[row_key(a)].append((a, b))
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
                # PoE2DB lists this row with other words: the same English
                # wording elsewhere, with this row's numbers.
                template, values = wording(text)
                korean = wordings.get(template, set())
                ko_names = names.get(row['name'], set())
                name = next(iter(ko_names)) if len(ko_names) == 1 else None
                if len(korean) == 1 and None not in korean and HANGUL.search(next(iter(korean))):
                    found = {(next(iter(korean)).format(*values), name or row['name'])}
                    how = 'PoE2DB wording'
                elif trade_text(text, lines):
                    found = {(trade_text(text, lines), name or row['name'])}
                    how = 'trade stat text'
                else:
                    gaps.append((page, row['source_id'], text,
                                 'PoE2DB rows that read the same differ in Korean' if korean else
                                 'neither PoE2DB nor the trade stat texts have it'))
                    continue
                borrowed.append((page, row['source_id'], text, how, name is None))
            texts = {t for t, _ in found}
            if len(texts) != 1:
                gaps.append((page, row['source_id'], text, 'ambiguous' if texts else 'missing'))
                continue
            ko = texts.pop()
            if outdated(text, ko):
                newer = trade_text(text, lines)
                # "#% increased" and "#% reduced" differ in one Korean word.
                if not newer and 'reduced' in text.lower() and ko.count('증가') == 1:
                    newer = ko.replace('증가', '감소')
                print(f'{page}: {text!r} reads {ko!r} on PoE2DB, written as {newer or ko!r}')
                ko = newer or ko
            if not same_numbers(text, ko):
                gaps.append((page, row['source_id'], text, 'numbers differ: ' + ko))
                continue
            out[row['source_id']] = [ko, sorted({n for t, n in found})[0]]
    return per_page, gaps, borrowed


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
    # The pages the window lists (classes.json), which may be more than the
    # pages manifest.json's scope names.
    pages = list(manifest['scope'])
    pages += [v['page'] for c in read(out_dir / 'classes.json')['classes'] for v in c['variants']
              if v['page'] not in pages]
    per_page, mod_gaps, borrowed = mod_texts(out_dir, pages, args.us, args.kr, trade_lines(args.trade))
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
        source = args.kr / f'{page}.source.json'
        if source.exists():
            title = plain(read(source)['baseitem']['link_name'])
        else:
            # No modifier page: the class link on the class's item list page
            # (scrape_poe2db.py --item-pages), as link_name is on a modifier
            # page, else the page title ("<name> - PoE2DB, ...").
            slug = cls['itemClass'].replace(' ', '_')
            item_page = args.kr / 'raw' / f'{slug}.html'
            text = item_page.read_text(encoding='utf-8') if item_page.exists() else ''
            found = [m for m in (re.search(r'<a class="ItemClasses[^"]*"[^>]*href="' + re.escape(slug) + r'"[^>]*>([^<]+)</a>', text),
                                 re.search(r'<title>([^<]+?) - PoE2DB', text)) if m and HANGUL.search(m[1])]
            title = html.unescape(found[0][1]).strip() if found else ''
        if title and re.search('[\uac00-\ud7a3]', title):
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
                'pair each Korean row with the English row of the craft data (by pool, family, level, text and '
                'name, or by the same English wording on another row). Modifiers PoE2DB does not list take the '
                'Korean trade site\'s stat texts.',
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
        'mods': f'{done}/{total} ids', 'mods_by_poe2db_wording': len({b[1] for b in borrowed if b[3] == 'PoE2DB wording'}),
        'mods_by_trade_stats': len({b[1] for b in borrowed if b[3] == 'trade stat text'}),
        'mods_with_english_affix_name': len({b[1] for b in borrowed if b[4]}),
        'mod_gaps': len({g[1] for g in mod_gaps}),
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
