"""Bring the craft tables up to the running game version where the upstream
tables are behind it (Python stdlib only).

The tables come from the upstream merge. Between its rebuilds a patch can
change a row, and rows of 0.5 that the game no longer rolls were carried over.
corrections.json lists what differs, each entry with its evidence:

  copy   rows another page has and the page lacks ("from", "names")
  set    fields of one row, found by its text and name as the upstream table
         has them
  drop   rows, found by their text; "ids" are their source_ids
  allow  an item class ("class") to essences and alloys of
         special-currencies.json ("rules", their ids)

A row keeps its id, so its Korean text and saved crafts still find it; a saved
craft with a dropped modifier keeps it as a retired one. Applying twice changes
nothing. An entry that finds neither the old nor the new state stops the run:
the upstream table changed, and the entry has to be checked again. So does a
copied row that no longer equals its source, and a dropped row that is still
there under another text.

    python -I -X utf8 build/craft/apply_corrections.py            # report
    python -I -X utf8 build/craft/apply_corrections.py --apply

Run it after every upstream merge that rebuilds the craft tables, before
build_ko.py.
"""
import argparse
import copy
import json
import pathlib

HERE = pathlib.Path(__file__).resolve().parent
DATA = HERE.parents[1] / 'frontend' / 'public' / 'craft' / 'data'


class Stale(Exception):
    """An entry that fits neither the uncorrected nor the corrected table."""


def rows_of(table, entry, text):
    return [r for r in table['mods'] if r['pool'] in entry['pools'] and r['text'] == text
            and entry.get('name', r['name']) == r['name']]


def correct(entry, page, tables):
    """Apply one entry to one page's table; returns the number of rows changed."""
    table, kind = tables[page], entry['do']
    if kind == 'copy':
        source, changed = tables[entry['from']]['mods'], 0
        for name in entry['names']:
            rows = [r for r in source if r['name'] == name and r['pool'] in entry['pools']]
            if not rows:
                raise Stale(f"{page}: {entry['from']} has no {name}")
            have = [r for r in table['mods'] if r['name'] == name and r['pool'] in entry['pools']]
            if have == rows:
                continue
            ids = {r['source_id'] for r in rows}
            if have or any(r['source_id'] in ids and r['pool'] in entry['pools'] for r in table['mods']):
                raise Stale(f"{page}: {name} differs from {entry['from']}'s")
            last = max(i for i, r in enumerate(table['mods']) if r['pool'] in entry['pools'])
            table['mods'][last + 1:last + 1] = copy.deepcopy(rows)
            changed += len(rows)
        return changed
    if kind == 'drop':
        gone = [r for text in entry['texts'] for r in rows_of(table, entry, text)]
        table['mods'] = [r for r in table['mods'] if not any(r is g for g in gone)]
        for r in table['mods']:
            if r['pool'] in entry['pools'] and r['source_id'] in entry['ids']:
                raise Stale(f"{page}: {r['text']!r} is a row to drop under another text")
        return len(gone)
    old, new = rows_of(table, entry, entry['text']), {**entry['set']}
    if len(old) == 1 and any(old[0].get(k) != v for k, v in new.items()):
        old[0].update(new)
        return 1
    named = {'name': new.get('name', entry.get('name'))} if 'name' in new or 'name' in entry else {}
    now = rows_of(table, {'pools': entry['pools'], **named}, new.get('text', entry['text']))
    if len(now) == 1 and all(now[0].get(k) == v for k, v in new.items()):
        return 0
    raise Stale(f"{page}: no single row reads {entry['text']!r}")


def allow(entry, rules):
    """Apply an allow entry to the special currency rules; returns the number of rules changed."""
    changed = 0
    for rule_id in entry['rules']:
        classes = rules.get(rule_id, {}).get('beforeClassIds')
        if not isinstance(classes, list):
            raise Stale(f"special-currencies: no rule {rule_id} limited to item classes")
        if entry['class'] not in classes:
            classes.append(entry['class'])
            changed += 1
    return changed


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--apply', action='store_true', help='write the craft tables')
    args = parser.parse_args()
    paths = {p.name.removesuffix('.mods.json'): p for p in DATA.glob('*.mods.json')}
    tables = {name: json.loads(p.read_text(encoding='utf-8')) for name, p in paths.items()}
    special = json.loads((DATA / 'special-currencies.json').read_text(encoding='utf-8'))
    changed = {}
    for entry in json.loads((HERE / 'corrections.json').read_text(encoding='utf-8'))['corrections']:
        if entry['do'] == 'allow':
            n = allow(entry, special['rules'])
            if n:
                changed['special-currencies'] = changed.get('special-currencies', 0) + n
                print(f"special-currencies: allow {entry['class']} {n}")
            continue
        for page in entry['pages']:
            n = correct(entry, page, tables)
            if n:
                changed[page] = changed.get(page, 0) + n
                print(f"{page}: {entry['do']} {n}")
    if args.apply:
        tables['special-currencies'], paths['special-currencies'] = special, DATA / 'special-currencies.json'
        for page in changed:
            text = json.dumps(tables[page], ensure_ascii=False, separators=(',', ':'))
            paths[page].write_bytes((text + '\n').encode('utf-8'))
    print(f"{sum(changed.values())} rows on {len(changed)} pages" + ('' if args.apply or not changed else '; --apply writes them'))


if __name__ == '__main__':
    main()
