"""Give the modifiers new in a game version Craft of Exile's weights (Python
stdlib only).

The craft tables come from the upstream merge, built from the game files,
which hold no weights: a modifier new in that version gets the weight of its
nearest relative there and the mark {"kind": "estimated"} ("~" in the craft
window). Once Craft of Exile lists the modifier with a weight of its own, that
weight is used and the mark goes, by the rule refresh_data.py has for weights
PoE2DB does not know.

A row is matched by its page, affix name, required level and numbers: its roll
ranges must be the source's, and the source's fixed numbers must stand in its
text (the craft tables list only numbers that roll). Anything else is left
estimated. Only marked rows change. Rows with a known weight are compared, and any that
disagree are reported: that means the match is wrong or the source changed.

    curl -A "<user agent>" "https://beta.craftofexile.com/json/poe2/<version>/data.json" -o coe.json
    curl -A "<user agent>" "https://beta.craftofexile.com/json/poe2/<version>/localization/english.json" -o coe-en.json
    python -I -X utf8 build/craft/apply_coe_weights.py coe.json coe-en.json            # report
    python -I -X utf8 build/craft/apply_coe_weights.py coe.json coe-en.json --apply

Run it again after every upstream merge that rebuilds the craft tables.
"""
import argparse
import collections
import importlib.util
import json
import pathlib
import re

HERE = pathlib.Path(__file__).resolve().parent
DATA = HERE.parents[1] / 'frontend' / 'public' / 'craft' / 'data'
# The craft data's pages for 1.0's shield classes.
PAGES = {'Shields_str': 'Tower_Shields', 'Shields_str_dex': 'Targes', 'Shields_str_int': 'Crest_Shields'}

spec = importlib.util.spec_from_file_location('extract_special_weights', HERE / 'extract_special_weights.py')
extract = importlib.util.module_from_spec(spec)
spec.loader.exec_module(extract)


def rolls(pairs):
    """The (min, max) pairs that roll, and the numbers that do not."""
    pairs = [tuple(sorted(abs(n) for n in p)) for p in pairs]
    rolling = sorted((round(a, 2), round(b, 2)) for a, b in pairs if a != b)
    return rolling, sorted(round(a, 2) for a, b in pairs if a == b)


def same_numbers(row, source):
    rolling, fixed = rolls((r['min'], r['max']) for r in row['ranges'])
    text = re.sub(r'\([^)]*\)', '', row['text'])
    fixed = fixed or sorted(float(n) for n in re.findall(r'\d+(?:\.\d+)?', text))
    if not fixed and re.search(r'\ban additional\b', text):
        fixed = [1.0]  # written as a word
    # A number that is only wording ("fire 2 additional Projectiles") is none of
    # the source's; the ranges then have to tell the row on their own.
    return rolling == source[0] and (fixed == source[1] or bool(rolling) and not source[1])


def coe_weights(data, labels):
    """page -> (affix name, level) -> [(roll ranges, weight)]"""
    mods = {m['id']: m for m in data['mods']['entries']}
    classes = {str(c['id']): extract.page_name(labels[c['label']]) for c in data['classes']['entries']}
    out = {}
    for class_id, weights in data['classmods'].items():
        page = out.setdefault(classes[class_id], collections.defaultdict(list))
        for mod_id, weight in weights.items():
            mod = mods.get(int(mod_id))
            if mod and isinstance(mod['label'], int):
                ranges = rolls(s['range'] for s in mod['stats'] if len(s.get('range') or ()) == 2)
                page[labels[mod['label']], mod['minlvl']].append((ranges, weight))
    return out


def weight_of(row, page):
    """The row's weight on the page, or None when the source is not sure."""
    found = page.get((row['name'], row['required_ilvl']), [])
    weights = {w for numbers, w in found if same_numbers(row, numbers)}
    return weights.pop() if len(weights) == 1 and max(weights) > 1 else None


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('data')
    parser.add_argument('english')
    parser.add_argument('--apply', action='store_true', help='write the weights into the craft tables')
    args = parser.parse_args()
    coe = coe_weights(extract.load(args.data, '{'), extract.load(args.english, '['))
    count = collections.Counter()
    for path in sorted(DATA.glob('*.mods.json')):
        name = path.name.removesuffix('.mods.json')
        text = path.read_text(encoding='utf-8')
        table = json.loads(text)
        page = coe.get(PAGES.get(name, name), {})
        for row in table['mods']:
            if row['pool'] != 'normal':
                continue
            weight = weight_of(row, page)
            if row.get('weightNote', {}).get('kind') != 'estimated':
                count['known, ' + ('not in the source' if weight is None else 'same' if weight == row['weight'] else 'DIFFERENT')] += 1
                if weight not in (None, row['weight']):
                    print(f"{name}: {row['name']} ({row['text']}): {row['weight']} here, {weight} in the source")
            elif weight is None:
                count['estimated, not in the source'] += 1
            else:
                count['estimated, ' + ('confirmed' if weight == row['weight'] else 'replaced')] += 1
                row['weight'] = weight
                del row['weightNote']
        if args.apply:
            new = json.dumps(table, ensure_ascii=False, separators=(',', ':')) + '\n'
            if new != text:
                path.write_text(new, encoding='utf-8', newline='\n')
    for what, n in sorted(count.items()):
        print(f'{n:6} {what}')


if __name__ == '__main__':
    main()
