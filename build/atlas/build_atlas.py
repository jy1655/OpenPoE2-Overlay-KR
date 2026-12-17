"""Build the atlas map table (biomes, bosses, boss damage types) from PoE2DB.

The campaign box shows, in an endgame map, the map's name, its biomes, its
boss and the kinds of damage the boss deals (what resistances to bring).
The table comes from PoE2DB's pages:

  - https://poe2db.tw/us/Waystones, section "EndGame Maps": the list of maps;
  - each map's page in English and Korean (/us/<Map>, /kr/<Map>): the
    area id the game logs ("Id: MapWaywardIsle"), biomes, boss names;
  - each boss's English page (/us/<Boss>): its skills' "Deals A to B
    <Type> Damage" lines, from which the boss's damage types are taken.

Requests go one at a time with a delay, under an OpenPoE2 Overlay KR user agent, and
every page is cached in %TEMP%/openpoe2-overlay-kr/poe2db-atlas (outside the repo), so
running the script again downloads nothing that is cached.

    python build/atlas/build_atlas.py            # fetch what is missing, build
    python build/atlas/build_atlas.py --offline  # build from the cache only

Output: internal/atlas/maps.json, embedded in the app. PoE2DB publishes
this data under CC BY-NC-SA 3.0; see NOTICE.
"""
import argparse
import datetime
import html
import json
import os
import pathlib
import re
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[2]
OUT = ROOT / 'internal' / 'atlas' / 'maps.json'
BASE = 'https://poe2db.tw'
USER_AGENT = 'OpenPoE2-Overlay-KR/dev (contact: https://github.com/jy1655/OpenPoE2-Overlay-KR)'
CACHE = pathlib.Path(os.environ.get('TEMP') or tempfile.gettempdir()) / 'openpoe2-overlay-kr' / 'poe2db-atlas'

DAMAGE_TYPES = ['Physical', 'Fire', 'Cold', 'Lightning', 'Chaos']
DEALS_RE = re.compile(r'Deals (?:([\d.,]+) to ([\d.,]+) )?(?:to )?(Physical|Fire|Cold|Lightning|Chaos) Damage')
# An attack's base damage is physical: "Base Damage: 425 — 637".
BASE_RE = re.compile(r'Base Damage: ([\d.,]+) \S ([\d.,]+)')
# "Converts 50 % of Physical damage to Fire damage"
CONVERT_RE = re.compile(r'Converts ([\d.]+) % of (Physical|Fire|Cold|Lightning) damage to (Fire|Cold|Lightning|Chaos) damage')
# "Gain 30% of Damage as Extra Fire Damage"
EXTRA_RE = re.compile(r'as Extra (Fire|Cold|Lightning|Chaos) [Dd]amage')
MAP_LINK_RE = re.compile(r'class="WorldAreas"[^>]*href="([^"/]+)">([^<]+)</a>')
PROP_RE = re.compile(r'<div class="property">([^:<]+): <span class=\'colourDefault\'>(.*?)</span></div>', re.S)
BOSS_LINK_RE = re.compile(r'href="/(?:us|kr)/([^"]+)">([^<]+)</a>')
TAGS_RE = re.compile(r'<tr><td>Tags</td><td>(.*?)</td></tr>', re.S)
SKIP = ('Hideout',)


def text(fragment):
    return re.sub(r'\s+', ' ', html.unescape(re.sub(r'<[^>]+>', ' ', fragment))).strip()


class Fetcher:
    def __init__(self, delay, offline):
        self.delay, self.offline, self.last, self.fetched = delay, offline, 0.0, 0

    def get(self, lang, page):
        CACHE.mkdir(parents=True, exist_ok=True)
        name = urllib.parse.unquote(page).replace('/', '_')
        path = CACHE / f'{lang}_{re.sub(r"[^A-Za-z0-9_.,-]", "_", name)}.html'
        if path.exists() and path.stat().st_size > 0:
            return path.read_text(encoding='utf-8')
        if self.offline:
            return None
        wait = self.last + self.delay - time.monotonic()
        if wait > 0:
            time.sleep(wait)
        url = f'{BASE}/{lang}/{page}'
        req = urllib.request.Request(url, headers={'User-Agent': USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                body = r.read().decode('utf-8')
        except urllib.error.HTTPError as e:
            print(f'  {url}: HTTP {e.code}', file=sys.stderr)
            body = None
        finally:
            self.last = time.monotonic()
        self.fetched += 1
        if body:
            path.write_text(body, encoding='utf-8')
        return body


def map_links(waystones):
    """The pages of the "EndGame Maps" section, in the page's order."""
    start = waystones.find('id="EndGameMaps"')
    end = waystones.find('id="MapLegends"', start)
    if start < 0 or end < 0:
        raise SystemExit('Waystones: no "EndGame Maps" section; did the page change?')
    out, seen = [], set()
    for page, name in MAP_LINK_RE.findall(waystones[start:end]):
        if page in seen or any(s in name for s in SKIP):
            continue
        seen.add(page)
        out.append((page, html.unescape(name)))
    return out


def map_blocks(page):
    """The areas a map's page describes, one block each from its own heading:
    one page can hold several area ids (1.0.0c pointed the ids of maps it took
    out at other maps: "Creek" is MapCreek and MapTrail)."""
    starts = [m.start() for m in re.finditer(r'<h4>', page)]
    blocks = [map_block(page[a:b]) for a, b in zip(starts, starts[1:] + [len(page)])]
    blocks = [b for b in blocks if b['id'].startswith('Map')]
    for b in blocks:  # a map's quest version ("<id>_Quest") names no biomes
        base = next((o for o in blocks if b['id'].startswith(o['id'] + '_')), None)
        if base and not b['biomes']:
            b['biomes'] = base['biomes']
    return blocks


def korean_block(area, blocks):
    """The Korean block for an English one: the same area's, unless PoE2DB's
    Korean data is from before a patch that gave the area another map's name
    and boss; then the block on the page that has that boss."""
    own = [b for b in blocks if b['id'] == area['id']]
    slugs = {slug for slug, _ in area['bosses']}
    for b in own + blocks:
        if {slug for slug, _ in b['bosses']} == slugs:
            return b
    return own[0] if own else {'name': '', 'biomes': [], 'bosses': []}


def map_block(page):
    """Id, name, biomes, bosses (slug, name) and tags of one area."""
    props = {k.strip(): v for k, v in PROP_RE.findall(page)}
    h4 = re.search(r'<h4>(.*?)</h4>', page, re.S)
    bosses = []
    for key, value in props.items():
        if key in ('Boss Fights', '보스전'):
            bosses = [(slug, html.unescape(n).strip()) for slug, n in BOSS_LINK_RE.findall(value)]
    biomes = [b.strip() for b in text(props.get('Biomes', '')).split(',') if b.strip()]
    tags = []
    if m := TAGS_RE.search(page):
        tags = [t.strip() for t in text(m.group(1)).split(',') if t.strip()]
    return {
        'id': text(props.get('Id', '')),
        'name': text(h4.group(1)) if h4 else '',
        'biomes': biomes,
        'bosses': bosses,
        'tags': tags,
    }


def boss_damage(page):
    """The damage types the boss's skills deal, the most damaging first.

    Read from the skill list PoE2DB renders (after "skill base values",
    before the Path of Building data dump): a spell's "Deals A to B <Type>
    Damage", an attack's "Base Damage: A - B" (physical), and the share of
    it a skill converts to another type. Each type is ranked by its biggest
    hit; base values only, as the page says (no map or rarity bonuses)."""
    body = text(re.sub(r'<script.*?</script>', '', page, flags=re.S))
    start = body.find('skill base values')
    if start < 0:
        return []
    end = body.find('src\\Data', start)
    body = body[start:end if end > 0 else len(body)]
    top = {}

    def hit(kind, v):
        top[kind] = max(top.get(kind, 0), v)

    num = lambda x: float(x.replace(',', '')) if x else 0
    for _, hi, kind in DEALS_RE.findall(body):
        hit(kind, num(hi))
    attack = max((num(hi) for _, hi in BASE_RE.findall(body)), default=None)
    if attack is not None:
        hit('Physical', attack)
        for pct, _, kind in CONVERT_RE.findall(body):
            hit(kind, attack * num(pct) / 100)
    for kind in EXTRA_RE.findall(body):
        hit(kind, 0)
    return [k.lower() for k in sorted(top, key=lambda k: (-top[k], DAMAGE_TYPES.index(k)))]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--delay', type=float, default=1.5, help='seconds between requests')
    ap.add_argument('--offline', action='store_true', help='use the cache only')
    ap.add_argument('--out', type=pathlib.Path, default=OUT)
    args = ap.parse_args()
    f = Fetcher(args.delay, args.offline)

    waystones = f.get('us', 'Waystones')
    if not waystones:
        raise SystemExit('no Waystones page')
    links = map_links(waystones)
    print(f'{len(links)} endgame map pages')

    maps, bosses, ko_boss = {}, {}, {}
    for i, (page, name) in enumerate(links):
        us, kr = f.get('us', page), f.get('kr', page)
        if not us:
            continue
        kr_blocks = map_blocks(kr) if kr else []
        for b in kr_blocks:
            ko_boss.update(b['bosses'])
        for m in map_blocks(us):
            if m['id'] in maps:
                continue
            k = korean_block(m, kr_blocks)
            # The biomes are the area's own, whatever map it now is.
            own = next((b for b in kr_blocks if b['id'] == m['id']), k)
            entry = {
                'id': m['id'],
                'name': m['name'] or name,
                'ko': k['name'] if k['name'] != m['name'] else '',
                'biomes': m['biomes'],
                'biomesKo': own['biomes'] if own['biomes'] != m['biomes'] else [],
                'bosses': [],
                'page': page,
            }
            for slug, bname in m['bosses']:
                if bname.startswith('[DNT'):  # not in the game
                    continue
                entry['bosses'].append({'slug': slug, 'name': bname})
                bosses[slug] = None
            maps[m['id']] = entry
        if (i + 1) % 20 == 0:
            print(f'  {i + 1}/{len(links)} map pages')

    for j, slug in enumerate(sorted(bosses)):
        page = f.get('us', slug)
        bosses[slug] = boss_damage(page) if page else None
        if slug not in ko_boss:  # no Korean map page names it yet
            title = re.search(r'<title>(.*?) - PoE2DB', f.get('kr', slug) or '', re.S)
            ko_boss[slug] = text(title.group(1)) if title else ''
        if (j + 1) % 20 == 0:
            print(f'  {j + 1}/{len(bosses)} boss pages')

    out_maps = []
    for m in sorted(maps.values(), key=lambda m: m['id']):
        for b in m['bosses']:
            slug = b.pop('slug')
            b['ko'] = ko_boss.get(slug, '')
            b['damage'] = bosses.get(slug) or []
        out_maps.append({k: v for k, v in m.items() if v not in ('', [], None)})
    if len(out_maps) < 80:
        raise SystemExit(f'only {len(out_maps)} maps parsed; did the pages change?')

    out = {
        'source': f'{BASE}/us/Waystones (EndGame Maps), {BASE}/us/<Map>, {BASE}/kr/<Map>, {BASE}/us/<Boss>',
        'license': 'CC BY-NC-SA 3.0 (poe2db.tw); game data (c) Grinding Gear Games, Korean text (c) Kakao Games',
        'built': datetime.date.today().isoformat(),
        'maps': out_maps,
    }
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps(out, ensure_ascii=False, indent=1) + '\n', encoding='utf-8')
    with_boss = sum(1 for m in out_maps if m.get('bosses'))
    with_dmg = sum(1 for m in out_maps if any(b.get('damage') for b in m.get('bosses', [])))
    with_biome = sum(1 for m in out_maps if m.get('biomes'))
    with_ko = sum(1 for m in out_maps if m.get('ko'))
    print(f'{len(out_maps)} maps: {with_ko} Korean names, {with_biome} biomes, {with_boss} bosses, '
          f'{with_dmg} boss damage types; {f.fetched} pages fetched -> {args.out}')


if __name__ == '__main__':
    main()
