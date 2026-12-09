#!/usr/bin/env python3
"""Zip the world-pack into `dist/nds_world.zip`.

Deterministic (sorted entries, fixed timestamp), like `balance-pack/build.py`,
so re-running it on unchanged inputs does not produce a new ConfigMap hash.

Run from the repo root:

    python3 k8s/apps/applications-dev/minecraft-nds-dev/world-pack/build.py
"""
from __future__ import annotations

import pathlib
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent
DIST = ROOT / "dist"
OUT = DIST / "nds_world.zip"

FILES = [ROOT / "pack.mcmeta"]
FILES += sorted((ROOT / "data").rglob("*"))

DIST.mkdir(parents=True, exist_ok=True)
with zipfile.ZipFile(OUT, "w", compression=zipfile.ZIP_DEFLATED) as z:
    for path in FILES:
        if not path.is_file():
            continue
        arcname = path.relative_to(ROOT).as_posix()
        info = zipfile.ZipInfo(arcname, date_time=(1980, 1, 1, 0, 0, 0))
        info.compress_type = zipfile.ZIP_DEFLATED
        info.external_attr = 0o644 << 16
        z.writestr(info, path.read_bytes())

print(f"ok: {OUT} ({OUT.stat().st_size} bytes)")
