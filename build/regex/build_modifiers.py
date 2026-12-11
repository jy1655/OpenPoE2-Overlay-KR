"""Build bilingual search entries from PoE2DB base-item modifier pools."""
import argparse
import hashlib
import html
import json
import re
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
# Rows whose English and Korean wording both changed but which are the same
# modifier (same printed Korean line, affix name and level): they keep the id
# saved selections know. 1.0: "Map contains # additional Summoning Circles".
RENAMED_IDS = {("tablet", "Area contains a Summoning Circle"): "tablet-780fae298865"}
CACHE = Path(tempfile.gettempdir()) / "openpoe2-overlay-kr-poe2db-regex"
OUT = ROOT / "frontend/src/lib/regex/modifiers.json"
UA = "OpenPoE2-Overlay-KR/dev (contact: https://github.com/jy1655/OpenPoE2-Overlay-KR)"
PAGES = {
    "waystone": [f"Waystones_{s}_tier" for s in ("low", "mid", "top")],
    "tablet": [s + "_Tablet" for s in "Breach Expedition Delirium Ritual Irradiated Overseer Abyss Temple".split()],
    "relic": [s + "_Relic" for s in "Urn Amphora Vase Seal Coffer Tapestry Incense".split()],
}


def fetch(url, filename, sources, refresh):
    path = CACHE / filename
    if refresh or not path.exists():
        time.sleep(3)
        req = urllib.request.Request(url, headers={"User-Agent": UA})
        with urllib.request.urlopen(req, timeout=40) as response:
            data = response.read()
        path.write_bytes(data)
    data = path.read_bytes()
    sources[url] = hashlib.sha256(data).hexdigest()
    return data


def pools_for(slug, lang, sources, refresh):
    page = fetch(f"https://poe2db.tw/{lang}/{slug}", f"{slug}.{lang}.html", sources, refresh)
    return json.JSONDecoder().raw_decode(page.decode().split("new ModsView(", 1)[1])[0]


def trade_stats(sources, refresh):
    # Identically worded equipment and relic stats use different IDs.
    url = "https://www.pathofexile.com/api/trade2/data/stats"
    data = json.loads(fetch(url, "trade-stats.json", sources, refresh))
    return {group["id"]: {entry["text"]: entry["id"] for entry in group["entries"]}
            for group in data["result"] if group["id"] in ("explicit", "sanctum")}


def lines(row):
    result = []
    for line in re.split(r"<br\s*/?>", row["str"]):
        if 'class="secondary"' in line:
            continue
        value = html.unescape(re.sub("<[^>]+>", "", line)).strip()
        if value:
            result.append(value)
    return result


NUMBER = r"\d+(?:\.\d+)?"
ROLL = re.compile(rf"\((-?{NUMBER})[—–](-?{NUMBER})\)")


def template(value):
    if ROLL.search(value):
        return ROLL.sub(lambda m: "-#" if m[1].startswith("-") else "#", value)
    return re.sub(NUMBER, "#", value)


def bilingual_templates(en, ko):
    if ROLL.search(en) or ROLL.search(ko):
        return template(en), template(ko)
    values = re.findall(NUMBER, en)
    # Korean spells out "Recently" and "each" as numbers. Keep those literals
    # separate from the roll. Two fixed durations can even reverse their order.
    if len(values) == 1 and re.findall(NUMBER, ko).count(values[0]) == 1:
        return template(en), re.sub(rf"(?<![\d.]){re.escape(values[0])}(?![\d.])", "#", ko)
    return en, ko


def shortest(text, aliases, corpus):
    """Consider literal fragments and line anchors against actual printed lines."""
    text = text.lower()
    aliases = {s.lower() for s in aliases}
    other = corpus - aliases
    partial = "\n" + "\n".join(sorted(other)) + "\n"
    for cost in range(2, len(text) + 3):
        for left, right in ((False, False), (True, False), (False, True), (True, True)):
            size = cost - left - right
            if size < 2:
                continue
            for i in range(len(text) - size + 1):
                part = text[i:i + size]
                if (left and i) or (right and i + size != len(text)):
                    continue
                if not part.isalpha() and not all(ch.isalpha() or ch == " " for ch in part):
                    continue
                if not part.strip() or part != part.strip():
                    continue
                needle = ("\n" if left else "") + part + ("\n" if right else "")
                if not all(needle in "\n" + s + "\n" for s in aliases):
                    continue
                if needle not in partial:
                    return ("^" if left else "") + part + ("$" if right else "")
    return None


def save(path, obj):
    path.write_text(json.dumps(obj, ensure_ascii=False, indent=2) + "\n", encoding="utf8", newline="\n")


def internal_names(row):
    """PoE2DB shows the game's internal stat name when it has no wording."""
    return [html.unescape(re.sub("<[^>]+>", "", line)).strip()
            for line in re.split(r"<br\s*/?>", row["str"]) if 'class="secondary"' in line]


def fill(known, other):
    """Put the known line's single roll or value into the other language's template."""
    if other.count("#") != 1:
        return None
    rolls = ROLL.findall(known)
    if rolls:
        match = ROLL.search(known)
        if len(rolls) != 1 or match[0].startswith("(-"):
            return None
        return other.replace("#", match[0])
    values = re.findall(NUMBER, known)
    return other.replace("#", values[0]) if len(values) == 1 else None


def resolve(known, lang, stats, complete):
    """Wording for the language PoE2DB left out of a row.

    First the trade API pairing in the glossary (both sites name the same
    stat id), then another row of this build that shows both languages.
    Returns (line, source) or (None, reason); never makes wording up."""
    key = template(known)
    if lang == "ko":
        glossary = {en for en, stat in stats.items() if stat["ko"] == key}
    else:
        glossary = {stats[key]["ko"]} if key in stats else set()
    pages = complete.get((lang, key), set())
    if len(glossary) == 1:
        candidates, source = glossary, "glossary"
    elif glossary and len(glossary & pages) == 1:
        candidates, source = glossary & pages, "glossary+page"
    elif not glossary and len(pages) == 1:
        candidates, source = pages, "page"
    elif glossary or pages:
        return None, "ambiguous"
    else:
        # The trade text may print a fixed count ("1 Additional Boss") where
        # the row rolls a range; the wording for other counts is not known.
        loose = re.sub(NUMBER, "#", key)
        fixed = any(re.sub(NUMBER, "#", stat["ko"] if lang == "ko" else en) == loose for en, stat in stats.items())
        return None, "trade text has a fixed number where this row rolls" if fixed else "no match"
    line = fill(known, next(iter(candidates)))
    if line is None:
        return None, "values do not fit the template"
    a, b = bilingual_templates(*((line, known) if lang == "ko" else (known, line)))
    if (b if lang == "ko" else a) != key:
        return None, "values do not fit the template"
    return line, source


def main(refresh):
    CACHE.mkdir(exist_ok=True)
    glossary = json.loads((ROOT / "docs/ko/glossary.json").read_text("utf8"))
    stats = glossary["stats"]
    sources, entries, differences = {}, {}, {}
    filled, skipped = {}, []
    trade = trade_stats(sources, refresh)
    rows_seen, complete = [], {}
    for category, pages in PAGES.items():
        for page in pages:
            pools = [pools_for(page, lang, sources, refresh) for lang in ("us", "kr")]
            for pool, rows in pools[0].items():
                if not isinstance(rows, list) or not rows or not isinstance(rows[0], dict) or "str" not in rows[0]:
                    continue
                for en, ko in zip(rows, pools[1][pool], strict=True):
                    if any(en[k] != ko[k] for k in ("ModFamilyList", "Level", "ModGenerationTypeID")):
                        raise ValueError(f"Bilingual row mismatch: {page}")
                    en_lines, ko_lines = map(lines, (en, ko))
                    rows_seen.append((category, page, pool, en, ko, en_lines, ko_lines))
                    if en_lines and ko_lines:
                        a, b = bilingual_templates(en_lines[0], ko_lines[0])
                        complete.setdefault(("ko", b), set()).add(a)
                        complete.setdefault(("en", a), set()).add(b)
    for category, page, pool, en, ko, en_lines, ko_lines in rows_seen:
        english = next(iter(en_lines), "")
        korean = next(iter(ko_lines), "")
        if not english and not korean:
            continue
        if not english or not korean:
            lang, known = ("ko", korean) if korean else ("en", english)
            line, source = resolve(known, lang, stats, complete)
            internal = internal_names(en if lang == "ko" else ko)
            if line is None:
                skipped.append(dict(page=page, pool=pool, name=en["Name"], level=int(en["Level"]),
                                    missing="en" if lang == "ko" else "ko", known=known,
                                    internal=internal, reason=source))
                continue
            if lang == "ko":
                english, en_lines = line, [line] + en_lines
            else:
                korean, ko_lines = line, [line] + ko_lines
            record = filled.setdefault((english, korean), dict(en=english, ko=korean, source=source,
                                                               internal=internal, pages=[]))
            if page not in record["pages"]:
                record["pages"].append(page)
        a, b = bilingual_templates(english, korean)
        stat = stats.get(a) or stats.get(a.lstrip("+"))
        entry = entries.setdefault((category, a), dict(category=category, en=a, ko=b))
        variant = dict(en=en_lines, ko=ko_lines, name=[en["Name"], ko["Name"]], level=int(en["Level"]))
        if variant not in entry.setdefault("variants", []):
            entry["variants"].append(variant)
        if entry["ko"] != b:
            raise ValueError((entry, b))
        group = trade["sanctum" if category == "relic" else "explicit"]
        trade_id = group.get(a) or group.get(a.lstrip("+"))
        if trade_id:
            entry["stat"] = trade_id
        if stat and b.lstrip("+") != stat["ko"].lstrip("+"):
            # Waystones and tablets can share English wording but not Korean.
            differences[category, a] = [b, stat["ko"]]
        match = ROLL.search(english)
        if match:
            span = sorted(abs(float(x)) for x in match.groups())
            if span not in entry.setdefault("ranges", []):
                entry["ranges"].append(span)
    for en, stat in stats.items():
        if (stat["group"] == "explicit" or en == "#% increased Movement Speed") and "|" not in stat["id"] and re.fullmatch(r"#% increased Movement Speed|\+?#% to (?:Fire|Cold|Lightning|Chaos|all Elemental) Resistances?|\+?# to (?:maximum Life|Spirit|Level of all (?:\w+ ){0,2}Skills)", en):
            key = en.lstrip("+")
            entries["core", key] = dict(category="core", en=key, ko=stat["ko"], stat=trade["explicit"].get(en, stat["id"]))
    entries["tablet", "# uses remaining"] = dict(category="tablet", en="# uses remaining",
        ko=stats["# uses remaining (Tablets)"]["ko"].split("(")[0],
        stat=stats["# uses remaining (Tablets)"]["id"])
    # Base-type wording comes directly from each client's item catalogue.
    items = glossary["items"]
    tier = "Waystone (Tier 1)"
    entries["waystone", template(tier)] = dict(category="waystone", en=template(tier), ko=template(items[tier]["ko"]))
    for (category, en), row in entries.items():
        row["id"] = category + "-" + hashlib.sha256(en.encode()).hexdigest()[:12]
        if (category, en) in differences and not any(other is not row and other["ko"] == differences[category, en][1] for other in entries.values()):
            row["koDB"] = row["ko"]
            row["ko"] = differences[category, en][1]
        if "ranges" in row:
            row["ranges"].sort(reverse=True)
    # An id is made from the English wording, and saved selections (favourites,
    # danger warnings) go by it. When a patch rewords the English of a modifier
    # ("Map contains ..." became "Area contains ..." in 1.0) and its Korean
    # wording in the same category stays, the row keeps the id it had in the
    # table this run replaces.
    previous = json.loads(OUT.read_text("utf8")) if OUT.exists() else []
    # Same English wording as before: the id it has, whatever it was made from
    # (so a later correction of the Korean wording does not move it either).
    stored = {(row["category"], row["en"]): row["id"] for row in previous}
    for (category, en), row in entries.items():
        row["id"] = RENAMED_IDS.get((category, en), stored.get((category, en), row["id"]))
    known = {row["id"] for row in previous} | set(RENAMED_IDS.values())
    by_korean = {}
    for row in previous:
        for wording in {row["ko"], row.get("koDB", row["ko"])}:
            by_korean.setdefault((row["category"], wording), []).append(row["id"])
    current = {row["id"] for row in entries.values()}
    kept = {}
    for row in entries.values():
        if row["id"] in known:
            continue
        ids = {i for wording in {row["ko"], row.get("koDB", row["ko"])} for i in by_korean.get((row["category"], wording), [])}
        if len(ids) == 1 and not (ids & current):
            kept.setdefault(next(iter(ids)), []).append(row)
    for old, rows in kept.items():
        if len(rows) == 1:  # two new rows with one old wording: neither is known to be it
            rows[0]["id"] = old
    print(f"{sum(len(r) == 1 for r in kept.values())} reworded rows keep their id")
    for lang in ("ko", "en"):
        corpus = {template(line).lower() for en, stat in stats.items()
                  for line in (en if lang == "en" else stat["ko"]).splitlines()}
        corpus.update((en if lang == "en" else obj["ko"]).lower() for en, obj in items.items())
        corpus.update((en if lang == "en" else obj["ko"]).lower() for en, obj in glossary["filters"].items())
        for row in entries.values():
            corpus.add(row[lang].lower())
            for variant in row.get("variants", []):
                corpus.update(template(line).lower() for line in variant[lang])
        for row in entries.values():
            aliases = [row[lang]]
            if lang == "ko" and "koDB" in row:
                aliases.append(row["koDB"])
            pattern = shortest(row[lang], aliases, corpus)
            if pattern:
                row[lang + "Pattern"] = pattern
    save(OUT, list(entries.values()))
    save(Path(__file__).with_name("manifest.json"), dict(license="CC BY-NC-SA 3.0", sources=sources,
         glossary="docs/ko/glossary.json", wordingDifferencesPoE2DBThenGlossary={en: pair for (_, en), pair in differences.items()},
         wordingFilledWherePoE2DBShowsOnlyTheStatName=list(filled.values()),
         rowsSkippedWithoutWordingInBothLanguages=skipped))
    sys.stdout.reconfigure(errors="backslashreplace")
    print(f"{len(entries)} entries; {len(filled)} wordings filled in; {len(skipped)} rows skipped")
    for row in skipped:
        print(f"skipped {row['page']}/{row['pool']} ({row['missing']} missing, {row['reason']}): "
              f"{row['known']} [{'; '.join(row['internal'])}]")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--refresh", action="store_true", help="replace cached HTML")
    main(parser.parse_args().refresh)
