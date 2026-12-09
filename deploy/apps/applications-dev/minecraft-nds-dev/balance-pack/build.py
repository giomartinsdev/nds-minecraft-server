#!/usr/bin/env python3
"""Zip the generated datapack into `dist/nds_balance.zip`.

The zip is deterministic (sorted entries, fixed timestamp) so re-running the
generator on the same inputs does not produce a new ConfigMap hash and does
not force a needless pod restart.

Run from the repo root after `generate.py`:

    python3 k8s/apps/applications-dev/minecraft-nds-dev/balance-pack/build.py
"""
from __future__ import annotations

import pathlib
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent
DIST = ROOT / "dist"
OUT = DIST / "nds_balance.zip"

FILES = [ROOT / "pack.mcmeta"]
FILES += sorted((ROOT / "data").rglob("*.json"))

if not (ROOT / "data" / "minecraft").is_dir():
    raise SystemExit("run generate.py first")

DIST.mkdir(parents=True, exist_ok=True)
with zipfile.ZipFile(OUT, "w", compression=zipfile.ZIP_DEFLATED) as z:
    for path in FILES:
        arcname = path.relative_to(ROOT).as_posix()
        info = zipfile.ZipInfo(arcname, date_time=(1980, 1, 1, 0, 0, 0))
        info.compress_type = zipfile.ZIP_DEFLATED
        info.external_attr = 0o644 << 16
        z.writestr(info, path.read_bytes())

print(f"ok: {OUT} ({OUT.stat().st_size} bytes, {len(FILES)} entries)")
