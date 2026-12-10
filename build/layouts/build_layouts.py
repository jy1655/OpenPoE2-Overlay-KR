"""Build the campaign areas' layout pictures and their source links.

The campaign box can show, for the area the player is in, how the area can
be laid out ("지형도"). The pictures are the PoE2 zone layouts of the
act-decoder in Lailloken's Exile-UI (https://github.com/Lailloken/Exile-UI,
MIT licence), drawn by its author: for each area a few pictures of what the
minimap shows at the entrance (the clues) and, after each clue, how the rest
of the area lies. File names are "<area id> <path>.jpg", the path being the
branch of clues ("2_1" is the first picture after clue 2; "x" any).

Every area also gets links to its pages elsewhere, for areas without
pictures and for more detail: PoE2DB in Korean (https://poe2db.tw/kr/<Page>,
the page's "Id:" checked against the area id) and poe2wiki
(https://www.poe2wiki.net/wiki/Area:<id with _ as ~>).

Requests go one at a time with a delay under an OpenPoE2 Overlay KR user agent, and
every download is cached in %TEMP%/openpoe2-overlay-kr/layouts (outside the repo), so
running the script again downloads nothing that is cached. The pictures are
pinned to one Exile-UI commit (EXILE_UI_COMMIT).

    python build/layouts/build_layouts.py            # fetch what is missing, build
    python build/layouts/build_layouts.py --offline  # build from the cache only

Output:
  frontend/public/layouts/<AreaId>/<path>.jpg  pictures, at most --max px
                                               (shrunk by build/layouts/shrink.go)
  frontend/public/layouts/legend.jpg           the act-decoder's legend
  frontend/public/layouts/LICENSE.txt          Exile-UI's MIT licence
  internal/campaign/layouts.json               the manifest, embedded in the app

Needs Go on PATH (for shrink.go). See NOTICE.
"""
import argparse
import datetime
import html
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[2]
GUIDE = ROOT / 'internal' / 'campaign' / 'guide.json'
MANIFEST = ROOT / 'internal' / 'campaign' / 'layouts.json'
PICTURES = ROOT / 'frontend' / 'public' / 'layouts'
SHRINK = ROOT / 'build' / 'layouts' / 'shrink.go'
USER_AGENT = 'OpenPoE2-Overlay-KR/dev (contact: https://github.com/jy1655/OpenPoE2-Overlay-KR)'
CACHE = pathlib.Path(os.environ.get('TEMP') or tempfile.gettempdir()) / 'openpoe2-overlay-kr' / 'layouts'

EXILE_UI = 'Lailloken/Exile-UI'
# Pinned: the newest commit of main when the pictures were taken in
# (2026-12-10); the folder last changed in ef5c917 (2026-05-09).
EXILE_UI_COMMIT = '31fd5da391e34dee8bbdbf144ab09895e4a166cb'
EXILE_UI_DIR = 'img/GUI/act-decoder/zones 2/'
POE2DB = 'https://poe2db.tw'
WIKI = 'https://www.poe2wiki.net/wiki/'
NAME_RE = re.compile(r'^(\S+) (\S+)\.jpg$')
ID_RE = re.compile(r"<div class=\"property\">Id: <span class='colourDefault'>([^<]+)</span>")


class Fetcher:
    def __init__(self, delay, offline):
        self.delay, self.offline, self.last, self.fetched = delay, offline, 0.0, 0

    def get(self, url, name):
        """The body of url (bytes), cached as CACHE/name; None if missing."""
        path = CACHE / name
        if path.exists() and path.stat().st_size > 0:
            return path.read_bytes()
        if self.offline:
            return None
        wait = self.last + self.delay - time.monotonic()
        if wait > 0:
            time.sleep(wait)
        req = urllib.request.Request(url, headers={'User-Agent': USER_AGENT})
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                body = r.read()
        except urllib.error.HTTPError as e:
            print(f'  {url}: HTTP {e.code}', file=sys.stderr)
            body = None
        finally:
            self.last = time.monotonic()
        self.fetched += 1
        if body:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(body)
        return body


def path_key(p):
    """Orders clue paths: by each step, numbers first, "x" (any) last."""
    return [(1, 0) if s == 'x' else (0, int(s)) if s.isdigit() else (2, s) for s in p.split('_')]


def guide_areas():
    """(id, English name, ids it is also logged as) of every guide area, in order."""
    g = json.loads(GUIDE.read_text(encoding='utf-8'))
    return [(a['id'], a['name'], a.get('also', [])) for act in g['acts'] for a in act['areas']]


def poe2db_page(f, area_id, name):
    """The PoE2DB page slug whose "Id:" is area_id, tried from the English name."""
    base = html.unescape(name).replace(' ', '_')
    tries = [base]
    if base.startswith('The_'):
        tries.append(base[4:])
    if "'" in base:
        tries.append(base.replace("'", ''))
    for slug in tries:
        body = f.get(f'{POE2DB}/us/{urllib.parse.quote(slug)}', f'poe2db/us_{re.sub(r"[^A-Za-z0-9_.,-]", "_", slug)}.html')
        if body and area_id in [m.strip() for m in ID_RE.findall(body.decode('utf-8', 'replace'))]:
            return slug
    return ''


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--delay', type=float, default=1.0, help='seconds between requests')
    ap.add_argument('--offline', action='store_true', help='use the cache only')
    ap.add_argument('--max', type=int, default=320, help='longest side of a picture, in pixels')
    ap.add_argument('--quality', type=int, default=72, help='JPEG quality')
    args = ap.parse_args()
    f = Fetcher(args.delay, args.offline)

    tree = f.get(f'https://api.github.com/repos/{EXILE_UI}/git/trees/{EXILE_UI_COMMIT}?recursive=1',
                 f'exile-ui/{EXILE_UI_COMMIT}/tree.json')
    if not tree:
        raise SystemExit('no Exile-UI file list')
    tree = json.loads(tree)
    if tree.get('truncated'):
        raise SystemExit('Exile-UI file list truncated')
    files = sorted(x['path'][len(EXILE_UI_DIR):] for x in tree['tree']
                   if x['type'] == 'blob' and x['path'].startswith(EXILE_UI_DIR) and x['path'].endswith('.jpg'))

    areas = guide_areas()
    # Pictures go under the id the game logs, as the guide spells it: an
    # area logged under more ids ("also") can have pictures for each part
    # (The Dreadnought: G2_12_1, G2_12_2).
    by_id = {}
    for area_id, _, also in areas:
        for i in [area_id, *also]:
            by_id[i.lower()] = i

    pictures, legend, unknown = {}, None, []
    for name in files:
        if name == 'explanation.jpg':
            legend = name
            continue
        m = NAME_RE.match(name)
        if not m or m.group(1).lower() not in by_id:
            unknown.append(name)
            continue
        pictures.setdefault(by_id[m.group(1).lower()], {})[m.group(2)] = name
    if unknown:
        print(f'  not a guide area, skipped: {", ".join(unknown)}', file=sys.stderr)
    if len(pictures) < 60:
        raise SystemExit(f'only {len(pictures)} areas with pictures; did Exile-UI change?')

    raw = lambda name: f'https://raw.githubusercontent.com/{EXILE_UI}/{EXILE_UI_COMMIT}/{urllib.parse.quote(EXILE_UI_DIR + name)}'
    cached = lambda name: CACHE / 'exile-ui' / EXILE_UI_COMMIT / name
    jobs = []
    if PICTURES.exists():
        for old in PICTURES.iterdir():
            if old.is_dir():
                shutil.rmtree(old)
            elif old.suffix == '.jpg':
                old.unlink()
    for n, (area_id, paths) in enumerate(sorted(pictures.items())):
        for p, name in paths.items():
            if f.get(raw(name), f'exile-ui/{EXILE_UI_COMMIT}/{name}') is None:
                raise SystemExit(f'missing {name}')
            jobs.append(f'{cached(name)}={PICTURES / area_id / (p + ".jpg")}')
        if (n + 1) % 20 == 0:
            print(f'  {n + 1}/{len(pictures)} areas downloaded')
    if legend and f.get(raw(legend), f'exile-ui/{EXILE_UI_COMMIT}/{legend}'):
        jobs.append(f'{cached(legend)}={PICTURES / "legend.jpg"}')
    license_text = f.get(f'https://raw.githubusercontent.com/{EXILE_UI}/{EXILE_UI_COMMIT}/LICENSE.md',
                         f'exile-ui/{EXILE_UI_COMMIT}/LICENSE.md')
    if not license_text:
        raise SystemExit('no Exile-UI licence')

    # One go run for all pictures: Windows caps a command line at 32k chars.
    for i in range(0, len(jobs), 60):
        subprocess.run(['go', 'run', str(SHRINK), '-max', str(args.max), '-quality', str(args.quality), *jobs[i:i + 60]],
                       check=True, cwd=ROOT)
    PICTURES.mkdir(parents=True, exist_ok=True)
    (PICTURES / 'LICENSE.txt').write_bytes(
        b'The pictures in this folder are the Path of Exile 2 zone layouts of the act-decoder\n'
        b'in Exile-UI by Lailloken (https://github.com/Lailloken/Exile-UI, commit '
        + EXILE_UI_COMMIT.encode() + b'),\nshrunk by build/layouts/build_layouts.py. '
        b'Its licence follows. The game icons drawn on them\n(waypoints, bosses, items) belong to '
        b'Grinding Gear Games.\n\n' + license_text.replace(b'\r\n', b'\n'))

    out_areas = {}
    for n, (area_id, name, also) in enumerate(areas):
        links = {}
        if page := poe2db_page(f, area_id, name):
            links['poe2db'] = page
        for i in [area_id, *also]:
            if i != area_id and i not in pictures:
                continue
            entry = {}
            if i in pictures:
                entry['pictures'] = sorted(pictures[i], key=path_key)
            entry.update(links)
            entry['wiki'] = 'Area:' + i.replace('_', '~')
            out_areas[i] = entry
        if (n + 1) % 20 == 0:
            print(f'  {n + 1}/{len(areas)} PoE2DB pages checked')

    out = {
        'source': f'https://github.com/{EXILE_UI}/tree/{EXILE_UI_COMMIT}/{EXILE_UI_DIR} (pictures); '
                  f'{POE2DB}/kr/<page>, {WIKI}<wiki> (links)',
        'license': 'Pictures: MIT (c) 2022 Lailloken (Exile-UI), game icons (c) Grinding Gear Games; links only to PoE2DB and poe2wiki',
        'commit': EXILE_UI_COMMIT,
        'built': datetime.date.today().isoformat(),
        'maxSide': args.max,
        'legend': 'legend.jpg' if legend else '',
        'areas': out_areas,
    }
    MANIFEST.write_text(json.dumps(out, ensure_ascii=False, indent=1) + '\n', encoding='utf-8', newline='\n')
    size = sum(p.stat().st_size for p in PICTURES.rglob('*') if p.is_file())
    n_pics = sum(len(v) for v in pictures.values())
    linked = sum(1 for e in out_areas.values() if 'poe2db' in e)
    print(f'{n_pics} pictures for {len(pictures)} areas ({size / 1024 / 1024:.2f} MiB in {PICTURES}); '
          f'{linked}/{len(out_areas)} areas with a PoE2DB page; {f.fetched} downloads -> {MANIFEST}')


if __name__ == '__main__':
    main()
