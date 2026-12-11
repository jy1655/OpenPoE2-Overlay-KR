"""Download PoE2DB's modifier pages for the craft data (Python stdlib only).

Parse literal data only; never execute the downloaded JavaScript.
Raw responses and provenance are preserved alongside extracted data.
build_data.py turns the output into the app's craft data; refresh_data.py
runs both.

    python build/craft/scrape_poe2db.py --pages Gloves_str Rings --output <dir>

--lang kr downloads PoE2DB's Korean edition of the same pages (same modifier
rows in the same order, game text in Korean) for build_ko.py; the currency
rules and the English-only checks are skipped there. Keep the output folder
outside the repository: raw pages are never committed.
"""
import argparse
import hashlib
import html as html_module
import json
import re
import time
import urllib.request
from datetime import datetime, timezone
from pathlib import Path


USER_AGENT = 'OpenPoE2-Overlay-KR/dev (contact: https://github.com/jy1655/OpenPoE2-Overlay-KR)'
# PoE2DB's language editions this scraper reads.
LANGS = ('us', 'kr')


def download(url, path):
    request = urllib.request.Request(url, headers={'User-Agent': USER_AGENT})
    with urllib.request.urlopen(request, timeout=45) as response:
        raw = response.read()
        metadata = {'url': url, 'status': response.status,
                    'sha256': hashlib.sha256(raw).hexdigest(), 'bytes': len(raw),
                    'last_modified': response.headers.get('Last-Modified')}
    path.write_bytes(raw)
    return raw.decode('utf-8'), metadata


# The trade site's static data in Korean (the Kakao Games edition) and English:
# the official names of currencies, essences, omens and runes by trade id,
# base types, and stat texts. No login is needed for these.
TRADE_DATA = {
    'trade-static.kr.json': 'https://poe.kakaogames.com/api/trade2/data/static',
    'trade-static.en.json': 'https://www.pathofexile.com/api/trade2/data/static',
    'trade-items.kr.json': 'https://poe.kakaogames.com/api/trade2/data/items',
    'trade-stats.kr.json': 'https://poe.kakaogames.com/api/trade2/data/stats',
    'trade-stats.en.json': 'https://www.pathofexile.com/api/trade2/data/stats',
}


def write_json(path, data):
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


def plain_text(markup):
    markup = re.sub(r'<br\s*/?>', '\n', markup, flags=re.I)
    return html_module.unescape(re.sub(r'<[^>]+>', '', markup))


def family_group(row):
    """The tier group of a row: its affix side and first family. A few game
    rows have no family (1.0's Daggers desecrated "Maximum Impales"); each of
    those is a group of its own."""
    family = row['ModFamilyList'][0] if row['ModFamilyList'] else ('', row['Name'], row['str'])
    return (str(row['ModGenerationTypeID']), family)


def normalize(data):
    result = []
    for pool in data['config']:
        rows = data.get(pool, [])
        levels = {}
        for row in rows:
            group = family_group(row)
            levels.setdefault(group, set()).add(int(row['Level']))
        levels = {group: sorted(values, reverse=True) for group, values in levels.items()}
        for row in rows:
            group = family_group(row)
            text = plain_text(row['str'])
            source_id = row.get('Code') or row.get('hover', '').rsplit('/', 1)[-1]
            id_origin = 'source code or hover identifier'
            if not source_id:
                source_id = 'local:' + hashlib.sha256(json.dumps(row, sort_keys=True).encode('utf-8')).hexdigest()
                id_origin = 'local content hash; source has no standalone modifier id'
            ranges = [{'min': float(low), 'max': float(high)} for low, high in
                      re.findall(r'\((-?\d+(?:\.\d+)?)[\u2014\u2013](-?\d+(?:\.\d+)?)\)', text)]
            result.append({
                'source_id': source_id, 'id_origin': id_origin,
                'pool': pool, 'affix': data['gen'].get(group[0], group[0]),
                'name': plain_text(row['Name']), 'families': row['ModFamilyList'],
                'tier': levels[group].index(int(row['Level'])) + 1,
                'tier_origin': 'derived with PoE2DB family/level ordering',
                # 1.0's Liquid Emotion rows (pool "liquid") have no drop weight.
                'required_ilvl': int(row['Level']), 'weight': int(row.get('DropChance', 0)),
                'text': text, 'ranges': ranges,
                'tags': row.get('fossil_no', []), 'spawn_tags': row.get('spawn_no', []),
                'adds_tags': row.get('adds_no', []),
                'source_html': row['str'],
            })
    return {'base': data['baseitem'], 'options': data['opt'], 'mods': result}


def pool_totals(mods, minimum=1, maximum=100):
    # Mirror the site's minimum-level filter: retain the highest tier of a
    # family even when that family's highest level is below the minimum.
    rows = [r for r in mods if r['pool'] == 'normal']
    group = lambda r: (r['affix'], r['families'][0] if r['families'] else r['source_id'])
    highest = {}
    for row in rows:
        highest[group(row)] = max(highest.get(group(row), 0), row['required_ilvl'])
    allowed = [r for r in rows if r['required_ilvl'] <= maximum and
               (r['required_ilvl'] >= minimum or r['required_ilvl'] == highest[group(r)])]
    return {affix: {'count': sum(1 for r in allowed if r['affix'] == affix and r['weight'] > 0),
                    'weight': sum(r['weight'] for r in allowed if r['affix'] == affix)}
            for affix in ['Prefix', 'Suffix']}


def parse_mod_page(html, url):
    marker = re.search(r'\bnew\s+ModsView\s*\(\s*', html)
    if not marker:
        raise ValueError(f'{url}: expected new ModsView(...) containing modifier data')
    try:
        data, end = json.JSONDecoder().raw_decode(html, marker.end())
        if not html[end:].lstrip().startswith(')'):
            raise ValueError('unexpected ModsView arguments')
        if 'normal' not in data['config'] or not data.get('normal'):
            raise ValueError('missing or empty normal modifier pool')
        normalized = normalize(data)
        if any(not row['source_id'] or not isinstance(row['families'], list)
               or row['required_ilvl'] < 0 or row['weight'] < 0
               for row in normalized['mods']):
            raise ValueError('invalid modifier row')
        if not any(row['weight'] > 0 for row in normalized['mods'] if row['pool'] == 'normal'):
            raise ValueError('normal modifier pool contains no positive weights')
    except (AttributeError, IndexError, KeyError, TypeError, ValueError) as exc:
        raise ValueError(f'{url}: unexpected ModsView modifier data ({exc})') from exc
    return data, normalized


def currency_rules(html, page_url, raw_dir, sources):
    script = re.search(r'<script\s+src="(https://cdn\.poe2db\.tw/js/ModsView\.[^"/]+\.js)"', html)
    if not script:
        raise ValueError(f'{page_url}: expected PoE2DB ModsView script')
    view, provenance = download(script[1], raw_dir / 'ModsView.js')
    sources.append(provenance)
    loader = re.search(r"""\.getScript\(\s*["'](/js/ModsCurrency(?:\.[a-zA-Z0-9_-]+)?\.js)["']""", view)
    if not loader:
        raise ValueError(f'{script[1]}: expected a ModsCurrency script loaded by getScript')
    url = 'https://poe2db.tw' + loader[1]
    source, provenance = download(url, raw_dir / 'ModsCurrency.js')
    sources.append(provenance)
    field = re.search(r'\bcurrencies2\s*=\s*', source)
    if not field:
        raise ValueError(f'{url}: expected a currencies2 object for PoE2')
    try:
        rules, end = json.JSONDecoder().raw_decode(source, field.end())
        if not source[end:].lstrip().startswith(';') or not isinstance(rules, dict) or not rules:
            raise ValueError('expected a nonempty JSON object followed by a semicolon')
        if any(not rule.get('name') or not rule.get('type') for rule in rules.values()):
            raise ValueError('currency missing a name or type')
        checks = [('transmute', 'beforeRarity', ['Normal']), ('aug', 'beforeRarity', ['Magic']),
                  ('regal', 'afterRarity', 'Rare'), ('exalted', 'beforeRarity', ['Rare'])]
        for key, prop, expected in checks:
            if rules[key].get(prop) != expected:
                raise ValueError(f'{key}.{prop} differs from expected {expected!r}')
    except (AttributeError, KeyError, TypeError, ValueError) as exc:
        raise ValueError(f'{url}: unexpected currencies2 data ({exc})') from exc
    return rules


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--pages', nargs='*', default=['Gloves_str'])
    parser.add_argument('--output', type=Path, default=Path(__file__).parent / 'data')
    parser.add_argument('--lang', choices=LANGS, default='us',
                        help="PoE2DB edition: us (English, the craft data) or kr (Korean texts for build_ko.py)")
    parser.add_argument('--delay', type=float, default=3, help='seconds between requests')
    parser.add_argument('--pages-only', action='store_true',
                        help='skip the ModsCurrency script (build_ko.py needs only the pages)')
    parser.add_argument('--item-pages', nargs='*', default=[],
                        help='item list pages (e.g. Tower_Shields) to keep in raw/ unparsed: build_ko.py reads '
                             'their base names and title for a class PoE2DB has no modifier page for')
    parser.add_argument('--trade-data', action='store_true',
                        help='also download the trade sites\' static, item and stat data (TRADE_DATA) for build_ko.py')
    args = parser.parse_args()
    if not args.pages and not args.trade_data and not args.item_pages:
        parser.error('--pages must include at least one modifier page unless --trade-data or --item-pages is selected')
    args.output.mkdir(parents=True, exist_ok=True)
    # A failed retry may have overwritten some of the previous generation.
    # Only a completed scrape may advertise those files for reuse.
    manifest_path = args.output / 'manifest.json'
    manifest_path.unlink(missing_ok=True)
    raw_dir = args.output / 'raw'
    raw_dir.mkdir(exist_ok=True)
    manifest = {'fetched_at_utc': datetime.now(timezone.utc).isoformat(), 'lang': args.lang,
                'scope': args.pages, 'sources': [], 'warnings': [
                    'Source data is not proof that every craft rule is complete or correct.',
                    'Shared source config can contain PoE1-only headings; empty pools must not be treated as supported.',
                    'Weights are community-derived, not authoritative game-file weights.',
                    'Game patch version has not been independently identified.',
                ]}
    summary = {'pages': {}, 'validation': []}
    for index, page in enumerate(args.pages):
        if not re.fullmatch(r'[A-Za-z0-9_-]+', page):
            raise ValueError('Invalid page name')
        if index:
            time.sleep(args.delay)
        html, provenance = download(f'https://poe2db.tw/{args.lang}/{page}', raw_dir / f'{page}.html')
        manifest['sources'].append(provenance)
        data, normalized = parse_mod_page(html, provenance['url'])
        write_json(args.output / f'{page}.source.json', data)
        write_json(args.output / f'{page}.mods.json', normalized)
        summary['pages'][page] = {
            'mod_rows': len(normalized['mods']),
            'nonempty_pools': {key: len(data[key]) for key in data['config'] if data.get(key)},
            'normal_pool_by_minimum_level': {str(level): pool_totals(normalized['mods'], level)
                                            for level in [1, 50, 70]},
        }
        print(json.dumps({'page': page, **summary['pages'][page]}, ensure_ascii=False))
        if index == 0 and args.lang == 'us' and not args.pages_only:
            rules = currency_rules(html, provenance['url'], raw_dir, manifest['sources'])
            write_json(args.output / 'currency-rules.source.json', rules)
            summary['currency_definitions'] = len(rules)
            summary['currency_types'] = {kind: sum(r.get('type') == kind for r in rules.values())
                                         for kind in sorted({r.get('type') for r in rules.values()})}
            summary['source_disabled_rules'] = [key for key, value in rules.items() if value.get('class') == 'disabled']
            summary['validation'].append('Source contains Normal -> Magic -> Rare rarity conditions and Rare-only Exalted.')
        if page == 'Gloves_str' and args.lang == 'us':
            # PoE2DB's own totals when the parser was written (2026-09). A patch
            # may change them legitimately, so a difference is reported, not
            # fatal; the parse is wrong only if the page looks broken too.
            expected = {1: (63700, 84500), 50: (18400, 31650), 70: (6200, 17450)}
            same = all((pool_totals(normalized['mods'], minimum)['Prefix']['weight'],
                        pool_totals(normalized['mods'], minimum)['Suffix']['weight']) == totals
                       for minimum, totals in expected.items())
            summary['validation'].append('Str gloves weight totals at minimum levels 1/50/70 '
                                         + ('match the September 2026 totals.' if same else
                                            'differ from the September 2026 totals (patch?).'))
    for index, page in enumerate(args.item_pages):
        if not re.fullmatch(r'[A-Za-z0-9_-]+', page):
            raise ValueError('Invalid page name')
        if index or args.pages:
            time.sleep(args.delay)
        _, provenance = download(f'https://poe2db.tw/{args.lang}/{page}', raw_dir / f'{page}.html')
        manifest['sources'].append(provenance)
    if args.trade_data:
        for index, (name, url) in enumerate(TRADE_DATA.items()):
            if index or args.pages or args.item_pages:
                time.sleep(args.delay)
            _, provenance = download(url, args.output / name)
            manifest['sources'].append(provenance)
    write_json(args.output / 'summary.json', summary)
    write_json(manifest_path, manifest)
    print(json.dumps({'currency_definitions': summary.get('currency_definitions'),
                      'currency_types': summary.get('currency_types'), 'validation': summary['validation']}))


if __name__ == '__main__':
    main()
