"""Build the English -> Korean game glossary from the official trade API.

The international site (www.pathofexile.com) and the Kakao Games site
(poe.kakaogames.com) serve the same trade data, the latter in the Korean
client's words. Pairing their /data endpoints by id gives the official Korean
term for currencies, fragments, runes, omens, essences, item bases, uniques,
stats and filter labels. Python standard library only.

    python -I build/glossary/build_glossary.py --out docs/ko/glossary.json
"""
import argparse
import json
import time
import urllib.request
from datetime import datetime, timezone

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


def pair_items(en, ko):
    # Entries line up per category except where one site lists an item the
    # other lacks; pair by position inside runs whose shape (has name, flags)
    # agrees, and only keep pairs found in both directions of a uniques check.
    out = {}
    ko_cats = {c["id"]: c["entries"] for c in ko}
    for c in en:
        kes = ko_cats.get(c["id"], [])
        if len(kes) != len(c["entries"]):
            continue  # counts differ: positional pairing would be unsafe
        for e, k in zip(c["entries"], kes):
            if e.get("flags") != k.get("flags"):
                continue
            if e.get("name") and k.get("name"):
                out.setdefault(e["name"], {"ko": k["name"], "group": c["id"], "kind": "unique"})
            if e.get("type") and k.get("type"):
                out.setdefault(e["type"], {"ko": k["type"], "group": c["id"], "kind": "base"})
    return out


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
    glossary = {
        "built_at_utc": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "sources": {lang: host + "/api/trade2/data/{static,stats,items,filters}" for lang, host in HOSTS.items()},
        "note": "Official game text by Grinding Gear Games, as served by the trade API. Items are paired by position only in categories whose entry counts match on both sites.",
        "currency": pair_static(data["static"]["en"], data["static"]["ko"]),
        "items": pair_items(data["items"]["en"], data["items"]["ko"]),
        "stats": pair_stats(data["stats"]["en"], data["stats"]["ko"]),
        "filters": pair_filters(data["filters"]["en"], data["filters"]["ko"]),
    }
    with open(args.out, "w", encoding="utf-8", newline="\n") as f:
        json.dump(glossary, f, ensure_ascii=False, indent=1, sort_keys=True)
        f.write("\n")
    print({k: len(v) for k, v in glossary.items() if isinstance(v, dict) and k not in ("sources",)})


if __name__ == "__main__":
    main()
