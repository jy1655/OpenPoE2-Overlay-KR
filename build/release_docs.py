"""Collect offline documentation from the source tree and pinned build inputs."""

import os
from pathlib import Path
import shutil
import subprocess


ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "frontend" / "dist"


def main():
    out = DIST / "release-docs"
    out.mkdir(parents=True, exist_ok=True)
    for source, name in [
        ("LICENSE", "LICENSE.txt"),
        ("NOTICE", "NOTICE.txt"),
        ("docs/ko/quick-start.md", "START-HERE-ko.txt"),
    ]:
        shutil.copyfile(ROOT / source, out / name)

    sections = []

    def include(label, path):
        sections.append(f"===== {label} =====\n\n{path.read_text(encoding='utf-8-sig').rstrip()}\n")

    for source in [
        "internal/campaign/LICENSE.path-of-levelling-2",
        "frontend/public/layouts/LICENSE.txt",
        "frontend/public/craft/data/LICENSE.txt",
        "frontend/public/craft/assets/fonts/Cinzel-LICENSE.txt",
        "frontend/node_modules/@fontsource/cinzel/LICENSE",
    ]:
        include(source, ROOT / source)
    include("Frontend bundle", DIST / "frontend-licenses.txt")
    goroot = subprocess.check_output(["go", "env", "GOROOT"], cwd=ROOT, text=True).strip()
    include("Go standard library", Path(goroot) / "LICENSE")

    # The release is a Windows build even when packaging on a Linux runner.
    env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
    template = "{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}"
    rows = subprocess.check_output(
        ["go", "list", "-deps", "-tags", "production", "-f", template, "."],
        cwd=ROOT, env=env, text=True,
    )
    for row in sorted(set(rows.splitlines()) - {""}):
        module, version, directory = row.split("|", 2)
        notices = sorted(p for p in Path(directory).iterdir() if p.is_file()
                         and p.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS")))
        if not notices:
            raise RuntimeError(f"Missing license for {module} {version}")
        for path in notices:
            include(f"{module} {version} / {path.name}", path)
    (out / "THIRD-PARTY.txt").write_text("\n".join(sections), encoding="utf-8", newline="\n")


if __name__ == "__main__":
    main()
