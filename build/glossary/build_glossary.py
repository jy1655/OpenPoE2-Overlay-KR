"""Build the English -> Korean game glossary from the official trade API.

The international site (www.pathofexile.com) and the Kakao Games site
(poe.kakaogames.com) serve the same trade data, the latter in the Korean
client's words. Pairing their /data endpoints by id gives the official Korean
term for currencies, fragments, runes, omens, essences, item bases, uniques,
stats and filter labels. Python standard library only.

The item lists have no ids; they are paired through the game-language table
(build/locale/build_locale.py ko, run that first) and, for names it lacks, by
position between the entries it does pair (see pair_items).

    python -I build/glossary/build_glossary.py --out docs/ko/glossary.json
"""
import argparse
import difflib
import json
import pathlib
import time
import urllib.request
from datetime import datetime, timezone

ROOT = pathlib.Path(__file__).resolve().parents[2]
# Item categories paired through the game-language table when the two sites'
# lists cannot be paired by position.
TABLE_ONLY = {"gem"}
# The share of a category's table pairs that must follow the same order on
# both sites before position pairs the names the table lacks.
ORDER_SHARE = 0.98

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


def reviewed_pairs():
    """English -> the Korean name (and item kind) checked by hand for a pair
    made by position (build/glossary/position-pairs.json)."""
    path = ROOT / "build/glossary/position-pairs.json"
    return json.loads(path.read_text(encoding="utf-8"))["pairs"] if path.exists() else {}


def pair_items(en, ko, known, reviewed):
    # The item lists carry no ids. The game-language table says which Korean
    # name an English one has; such a pair is kept when the Korean site lists
    # that name in the category. Names the table lacks (a patch's new bases
    # reach the trade sites before the table) are paired by position: the two
    # lists are lined up on the entries the table does pair, and what lies
    # between two such runs is paired one to one when both sides hold the
    # same number of entries of the same shape. A site that lacks a few
    # entries only costs the stretch they are in. Position is trusted only in
    # a category whose table pairs follow the same order on both sites: since
    # 1.0 the gems are ordered differently, and are paired by the table alone.
    # Position is a guess all the same (two new names next to each other can
    # be swapped on one site): such a pair is kept only once it was checked
    # by hand and listed in position-pairs.json, and is reported until then.
    out, report, unreviewed = {}, {}, []
    ko_cats = {c["id"]: c["entries"] for c in ko}
    fields = (("name", "unique"), ("type", "base"))
    for c in en:
        ens, kes = c["entries"], ko_cats.get(c["id"], [])
        listed = {k.get(f) for k in kes for f in ("name", "type")}

        def table_name(value):
            names = known.get(value, set()) & listed
            return next(iter(names)) if len(names) == 1 else None

        # An entry's key is its Korean (name, type) by the table; an entry
        # the table cannot name fully matches nothing.
        en_keys = []
        for i, e in enumerate(ens):
            key = tuple(table_name(e[f]) if e.get(f) else "" for f, _ in fields)
            en_keys.append(("?", i) if None in key else key)
        ko_keys = [tuple(k.get(f, "") for f, _ in fields) for k in kes]
        blocks = difflib.SequenceMatcher(None, en_keys, ko_keys, autojunk=False).get_matching_blocks()
        named = sum(1 for key in en_keys if key[0] != "?" and key in set(ko_keys))
        in_order = sum(b.size for b in blocks)
        ordered = c["id"] not in TABLE_ONLY and named > 0 and in_order >= named * ORDER_SHARE

        by_table = by_position = 0
        for e in ens:
            for f, kind in fields:
                if e.get(f) and e[f] not in out and table_name(e[f]):
                    out[e[f]] = {"ko": table_name(e[f]), "group": c["id"], "kind": kind}
                    by_table += 1
        unpaired = 0
        if ordered:
            ei = ki = 0
            for b in blocks:
                gap_en, gap_ko = ens[ei:b.a], kes[ki:b.b]
                same_shape = len(gap_en) == len(gap_ko) and all(
                    e.get("flags") == k.get("flags") and bool(e.get("name")) == bool(k.get("name"))
                    and all(not e.get(f) or table_name(e[f]) in (None, k.get(f)) for f, _ in fields)
                    for e, k in zip(gap_en, gap_ko))
                if same_shape:
                    for e, k in zip(gap_en, gap_ko):
                        for f, kind in fields:
                            if not e.get(f) or e[f] in out or not k.get(f):
                                continue
                            checked = reviewed.get(e[f])
                            if not checked or checked["ko"] != k[f]:
                                unreviewed.append((c["id"], e[f], k[f]))
                                continue
                            out[e[f]] = {"ko": k[f], "group": c["id"], "kind": kind}
                            if checked.get("category"):
                                out[e[f]]["category"] = checked["category"]
                            by_position += 1
                else:
                    unpaired += len(gap_en)
                ei, ki = b.a + b.size, b.b + b.size
        # A checked pair does not need the position: gems are in another order
        # on each site.
        for e in ens:
            for f, kind in fields:
                checked = reviewed.get(e.get(f))
                if checked and e[f] not in out and checked["ko"] in listed:
                    out[e[f]] = {"ko": checked["ko"], "group": c["id"], "kind": kind}
                    if checked.get("category"):
                        out[e[f]]["category"] = checked["category"]
                    by_position += 1
        for e in ens:
            for f, _ in fields:
                if e.get(f) in out and reviewed.get(e[f], {}).get("was"):
                    out[e[f]]["was"] = reviewed[e[f]]["was"]
        missing = sorted({e[f] for e in ens for f, _ in fields if e.get(f) and e[f] not in out})
        report[c["id"]] = "%d by the game-language table, %d by position%s; %d entries here, %d on the Korean site; %d names unpaired%s" % (
            by_table, by_position,
            "" if ordered else " (order differs: %d of %d table pairs in order)" % (in_order, named),
            len(ens), len(kes), len(missing),
            (": " + ", ".join(missing[:12]) + (" …" if len(missing) > 12 else "")) if missing else "")
    return out, report, unreviewed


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
    items, report, unreviewed = pair_items(data["items"]["en"], data["items"]["ko"], game_names(), reviewed_pairs())
    for category, line in report.items():
        print("items", category + ":", line)
    for category, english, korean in unreviewed:
        print("NOT PAIRED, check by hand and add to build/glossary/position-pairs.json:", category, "|", english, "->", korean)
    glossary = {
        "built_at_utc": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "sources": {lang: host + "/api/trade2/data/{static,stats,items,filters}" for lang, host in HOSTS.items()},
        "note": "Official game text by Grinding Gear Games, as served by the trade API. Items carry no ids: a pair is kept when the game-language table (internal/overlay/data/locale/ko.json) names it and the Korean site lists that name, or by position between such pairs in a category the two sites list in the same order (never the gems) once the pair was checked by hand (build/glossary/position-pairs.json).",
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
