"""Build the guides' PoE2DB 1.0 atlas effects and named passive references.

Run from any directory with Python 3. See NOTICE for attribution and license.
"""
import json
from pathlib import Path
import re
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "internal/guides"
VERSION = "1.0"
UA = "OpenPoE2-Overlay-KR/dev (contact: https://github.com/jy1655/OpenPoE2-Overlay-KR)"

# Atlas lines a patch changed that PoE2DB still has as they were, in the words
# of the official notes (English and Korean, 1.0.0c: "Desert Adept"). A line
# PoE2DB has updated is no longer found here and stays PoE2DB's.
CORRECTIONS = {
    "Rare Monsters in Desert Areas have doubled Effectiveness": [
        "Rare Monster Packs in Desert Areas have a 15% increased chance to have an Additional Rare Monster",
        "사막 지역 내 희귀 몬스터 무리가 추가 희귀 몬스터를 1마리 보유할 확률 15% 증가"],
    "20% increased Toughness of Monsters in Desert Areas": [
        "Rare Monsters in Desert Areas have a 20% increased chance of Monster Modifiers",
        "사막 지역 내 희귀 몬스터가 몬스터 속성을 보유할 확률 20% 증가"],
}


def nodes(tree, lang):
    url = f"https://poe2db.tw/data/{tree}-skill-tree/{VERSION}/data_{lang}.json"
    with urlopen(Request(url, headers={"User-Agent": UA}), timeout=60) as response:
        return json.load(response)["nodes"]


def clean(line):
    return re.sub(r"\[([^]|]+)(?:\|([^]]+))?\]", lambda m: m[2] or m[1], line)


def save(name, data):
    (OUT / name).write_text(json.dumps(data, ensure_ascii=False, sort_keys=True,
                                      separators=(",", ":")) + "\n", encoding="utf-8")


def main():
    glossary = json.loads((ROOT / "docs/ko/glossary.json").read_text(encoding="utf-8"))["stats"]
    effects, names = {}, {}
    for tree in ("atlas", "passive"):
        en, ko = nodes(tree, "us"), nodes(tree, "kr")
        for key, node in en.items():
            if key == "root":
                continue
            local = ko[key]
            # A node PoE2DB has no Korean text for yet ("[DNT] ???", fewer
            # lines) keeps its English text.
            translated = not local.get("name", "").startswith("[DNT]") and len(local.get("stats", [])) == len(node.get("stats", []))
            if not translated:
                print(f"{tree} {key}: no Korean text, kept in English: {node.get('name')}")
                local = node
            if node.get("name") and local.get("name") and translated:
                names[local["name"]] = node["name"]
            if tree != "atlas":
                continue
            lines = []
            for english, korean in zip(node.get("stats", []), local.get("stats", []), strict=True):
                english, korean = clean(english), clean(korean)
                numbers = re.findall(r"-?\d+(?:\.\d+)?", english)
                template = re.sub(r"-?\d+(?:\.\d+)?", "#", english)
                term = glossary.get(template, {}).get("ko", "")
                if len(numbers) == term.count("#") == 1:
                    korean = term.replace("#", numbers[0])
                lines.append(CORRECTIONS.get(english, [english, korean]))
            effects[key] = lines
    save("atlas_nodes.json", effects)
    save("passive_names.json", names)


if __name__ == "__main__":
    main()
