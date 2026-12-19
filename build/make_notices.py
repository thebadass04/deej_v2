"""Writes THIRD_PARTY_NOTICES.txt with the licence of everything inside the app.

Run after changing dependencies: python build/make_notices.py
"""
import json
import os
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
# Packages whose code ends up in the built interface.
FRONTEND = ["@wailsio/runtime", "lucide-react", "react", "react-dom", "scheduler", "tailwindcss"]
NAMES = ("licen", "copying", "notice")


def texts(folder):
    files = sorted(f for f in folder.iterdir() if f.is_file() and f.name.lower().startswith(NAMES))
    return "\n\n".join(f.read_text("utf-8", errors="replace").strip() for f in files)


def go(*args):
    env = {**os.environ, "GOOS": "windows", "GOARCH": "amd64", "CGO_ENABLED": "0"}
    return subprocess.run(["go", *args], cwd=ROOT, env=env, check=True, capture_output=True, text=True, encoding="utf-8").stdout


parts = [("Icon, from deej (https://github.com/omriharel/deej)", (ROOT / "build/windows/icon-LICENSE.txt").read_text("utf-8").strip())]
listed = go("list", "-deps", "-tags", "production", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", ".")
for line in sorted(set(filter(None, listed.splitlines()))):
    path, version, folder = line.split("\t")
    parts.append((f"{path} {version}", texts(Path(folder))))
parts.append(("Go standard library", texts(Path(go("env", "GOROOT").strip()))))
for name in FRONTEND:
    folder = ROOT / "frontend" / "node_modules" / name
    info = json.loads((folder / "package.json").read_text("utf-8"))
    # @wailsio/runtime has no file of its own: it belongs to Wails, listed above.
    parts.append((f"{name} {info['version']}", texts(folder) or f"Licence: {info['license']}"))

rule = "=" * 78
body = "\n\n".join(f"{rule}\n{name}\n{rule}\n\n{text}" for name, text in parts)
(ROOT / "THIRD_PARTY_NOTICES.txt").write_text(
    f"deej_v2 contains the following software. Each part keeps its own licence.\n\n{body}\n", "utf-8", newline="\n")
print(len(parts), "parts; without a licence:", [name for name, text in parts if not text] or "none")
