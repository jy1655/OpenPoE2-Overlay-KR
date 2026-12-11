"""Build the English -> Korean game glossary from the official trade API.

The international site (www.pathofexile.com) and the Kakao Games site
(poe.kakaogames.com) serve the same trade data, the latter in the Korean
client's words. Pairing their /data endpoints by id gives the official Korean
term for currencies, fragments, runes, omens, essences, item bases, uniques,
stats and filter labels. Python standard library only.

The item lists have no ids; they are paired through the game-language table
(build/locale/build_locale.py ko, run that first) and by position where a
whole category agrees with it.

    python -I build/glossary/build_glossary.py --out docs/ko/glossary.json
"""
import argparse
import json
import pathlib
import time
import urllib.request
from datetime import datetime, timezone

ROOT = pathlib.Path(__file__).resolve().parents[2]
# Item categories paired through the game-language table when the two sites'
# lists cannot be paired by position.
TABLE_ONLY = {"gem"}

UA = "OpenPoE2-Overlay-KR/dev (contact: https://github.com/jy1655/OpenPoE2-Overlay-KR)"
HOSTS = {"en": "https://www.pathofexile.com", "ko": "https://poe.kakaogames.com"}


def get(host, path):
    req = urllib.request.Request(host + "/api/trade2/data/" + path, headers={"User-Agent": UA})
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.load(r)["result"]


def pair_static(en, ko):
    ko_by_id = {e["id"]: e.get("text") for c in ko for e in c["entries"]}
    out = {}
    for c in en:
        for e in c["entries"]:
            k = ko_by_id.get(e["id"])
            if e.get("text") and k:
                out[e["text"]] = {"ko": k, "id": e["id"], "group": c["id"]}
    return out


def pair_stats(en, ko):
    ko_by_id = {e["id"]: e["text"] for c in ko for e in c["entries"]}
    out = {}
    for c in en:
        for e in c["entries"]:
            k = ko_by_id.get(e["id"])
            if k:
                out.setdefault(e["text"], {"ko": k, "id": e["id"], "group": c["id"]})
    return out


def game_names():
    """English -> the Korean names the game-language table has for it
    (internal/overlay/data/locale/ko.json, from the game files)."""
    table = json.loads((ROOT / "internal/overlay/data/locale/ko.json").read_text(encoding="utf-8"))
    out = {}
    for rows in table["names"].values():
        for row in rows:
            out.setdefault(row[1], set()).add(row[0])
    return out


def pair_items(en, ko, known):
    # The item lists carry no ids. A category whose entry counts differ on
    # the two sites is left out, except the gems (TABLE_ONLY): their names
    # are searched for and shown in the patch notes, so they are paired
    # through the table alone then. In the others the game-language table says
    # which Korean name an English one has; such a pair is kept when the
    # Korean site lists that name in the category. The two lists used to be
    # in the same order and are paired by position where the table has no
    # name, but only in a category where every position agrees with the
    # table: since 1.0 the gems are ordered differently on the two sites.
    out, report = {}, {}
    ko_cats = {c["id"]: c["entries"] for c in ko}
    for c in en:
        kes = ko_cats.get(c["id"], [])
        same_count = len(kes) == len(c["entries"])
        if not same_count and c["id"] not in TABLE_ONLY:
            report[c["id"]] = "left out: %d entries here, %d on the Korean site" % (len(c["entries"]), len(kes))
            continue
        listed = {k.get(f) for k in kes for f in ("name", "type")}
        fields = (("name", "unique"), ("type", "base"))
        aligned = same_count and all(not (known.get(e[f], set()) & listed) or k.get(f) in known[e[f]]
                                     for e, k in zip(c["entries"], kes) for f, _ in fields if e.get(f))
        by_table = by_position = 0
        for i, e in enumerate(c["entries"]):
            k = kes[i] if aligned else {}
            for f, kind in fields:
                if not e.get(f) or e[f] in out:
                    continue
                names = known.get(e[f], set()) & listed
                if aligned and e.get("flags") == k.get("flags") and k.get(f) and (not names or k[f] in names):
                    out[e[f]] = {"ko": k[f], "group": c["id"], "kind": kind}
                    by_position += 1
                elif len(names) == 1:
                    out[e[f]] = {"ko": next(iter(names)), "group": c["id"], "kind": kind}
                    by_table += 1
        report[c["id"]] = "%d by position, %d by the game-language table%s" % (
            by_position, by_table, "" if aligned else " (order differs)" if same_count else " (%d entries here, %d on the Korean site)" % (len(c["entries"]), len(kes)))
    return out, report


def pair_filters(en, ko):
    out = {}
    ko_groups = {g["id"]: g for g in ko}
    for g in en:
        kg = ko_groups.get(g["id"])
        if not kg:
            continue
        if g.get("title") and kg.get("title"):
            out[g["title"]] = {"ko": kg["title"], "id": g["id"]}
        kf = {f["id"]: f for f in kg.get("filters", [])}
        for f in g.get("filters", []):
            k = kf.get(f["id"])
            if k and f.get("text") and k.get("text"):
                out.setdefault(f["text"], {"ko": k["text"], "id": g["id"] + "." + f["id"]})
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    args = ap.parse_args()
    data = {}
    for name in ("static", "stats", "items", "filters"):
        data[name] = {}
        for lang, host in HOSTS.items():
            data[name][lang] = get(host, name)
            time.sleep(1.5)
    items, report = pair_items(data["items"]["en"], data["items"]["ko"], game_names())
    for category, line in report.items():
        print("items", category + ":", line)
    glossary = {
        "built_at_utc": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "sources": {lang: host + "/api/trade2/data/{static,stats,items,filters}" for lang, host in HOSTS.items()},
        "note": "Official game text by Grinding Gear Games, as served by the trade API. Items carry no ids: a category is used only when its entry counts match on both sites (gems always), and a pair only when the game-language table (internal/overlay/data/locale/ko.json) names it and the Korean site lists that name, or by position where the whole category agrees with that table.",
        "currency": pair_static(data["static"]["en"], data["static"]["ko"]),
        "items": items,
        "stats": pair_stats(data["stats"]["en"], data["stats"]["ko"]),
        "filters": pair_filters(data["filters"]["en"], data["filters"]["ko"]),
    }
    with open(args.out, "w", encoding="utf-8", newline="\n") as f:
        json.dump(glossary, f, ensure_ascii=False, indent=1, sort_keys=True)
        f.write("\n")
    print({k: len(v) for k, v in glossary.items() if isinstance(v, dict) and k not in ("sources",)})


if __name__ == "__main__":
    main()
