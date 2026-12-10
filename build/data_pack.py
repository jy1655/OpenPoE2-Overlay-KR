"""Package the regenerated files described by the checked-in schema-1 manifest."""
import argparse
import json
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument("output", type=Path, nargs="?", default=Path("OpenPoE2-Overlay-KR-data.zip"))
args = parser.parse_args()
manifest = root / "internal/datapack/manifest.json"
with ZipFile(args.output, "x", ZIP_DEFLATED) as pack:
    pack.write(manifest, "manifest.json")
    for dataset in json.loads(manifest.read_text(encoding="utf-8"))["sets"]:
        for pattern in dataset["files"]:
            paths = sorted(root.glob(pattern))
            if not paths:
                raise ValueError(f"No files for {pattern}")
            for path in paths:
                pack.write(path, path.relative_to(root).as_posix())
