#!/usr/bin/env python3
"""Check that every icon the menu can request exists in the Bedrock pack.

The defect this test hunts is silent: a `model` whose PNG is not in the pack
becomes a purple-and-black cube on mobile (the missing texture), not an error.
It happened with `heart_of_the_sea` and `bell` in the per-material map, and
would happen again if the sheet gained an icon nobody packaged.

## What it compares

1. every `icons/<file>` referenced in code (Go API, Java plugin, SQL seed)
   has `textures/items/<file>.png` inside the `.mcpack`;
2. every PNG from the sheet is in the `.mcpack` (the inverse: nothing was left out);
3. `backpack` is there — the backpack icon, easy to forget because it is not a
   `coracao_*`.

## Run

    python3 build_bedrock_ui_pack.py --out dist
    python3 check_bedrock_ui_pack.py dist/nds-ui.mcpack

Exits with code 1 and the list of missing icons, to paste into chat.
"""

import argparse
import json
import os
import re
import subprocess
import sys
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
# bedrock-ui-pack → nds-minecraft-server → dev → apps → k8s → repo root
REPO = os.path.normpath(os.path.join(HERE, "..", "..", "..", "..", ".."))
ICONS_DIR = os.path.normpath(
    os.path.join(HERE, "..", "gui-pack", "assets", "nascerdosol", "textures", "item", "icons")
)
# Where the menu can name an icon. The three cover different sources: the API
# decides the `model` (Go), the plugin translates it into a path (Java), and the
# seed writes the menu rows (SQL).
SOURCES = [
    "modules/api/internal",
    "apps/minecraft-plugin/src",
    "modules/api/internal/postgres/seed.sql",
]
MODEL_RE = re.compile(r"icons/[a-z0-9_]+")


def referenced():
    """{file name} that code may request as `icons/<name>`."""
    out = set()
    for rel in SOURCES:
        path = os.path.join(REPO, rel)
        if not os.path.exists(path):
            continue
        files = [path] if os.path.isfile(path) else []
        if os.path.isdir(path):
            for root, _, names in os.walk(path):
                for name in names:
                    if name.endswith((".go", ".java", ".sql")):
                        files.append(os.path.join(root, name))
        for f in files:
            with open(f, encoding="utf-8", errors="replace") as fh:
                for m in MODEL_RE.findall(fh.read()):
                    out.add(m[len("icons/"):])
    return out


def shipped(pack_path):
    with zipfile.ZipFile(pack_path) as zf:
        names = zf.namelist()
    return {n[len("textures/items/"):-len(".png")]
            for n in names if n.startswith("textures/items/") and n.endswith(".png")}


def bench():
    if not os.path.isdir(ICONS_DIR):
        raise SystemExit(f"could not find the sheet at {ICONS_DIR}")
    return {n[:-len(".png")] for n in os.listdir(ICONS_DIR) if n.endswith(".png")}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("pack", nargs="?",
                    default=os.path.join(HERE, "dist", "nds-ui.mcpack"))
    args = ap.parse_args()
    if not os.path.exists(args.pack):
        raise SystemExit(f"pack not found: {args.pack} (run build_bedrock_ui_pack.py)")

    have = shipped(args.pack)
    want = referenced()
    board = bench()

    missing = sorted(want - have)
    absent = sorted(board - have)
    extra = sorted(have - board - {"pack_icon"})

    problems = []
    # `pack_icon` is the pack icon (not a button) and does not come from the sheet.
    if missing:
        problems.append("the plugin may request but the pack is missing: " + ", ".join(missing))
    if absent:
        problems.append("is on the sheet but not in the pack: " + ", ".join(absent))
    if "backpack" not in have:
        problems.append("the backpack icon (backpack) is not in the pack")
    if extra:
        problems.append("in the pack without being on the sheet: " + ", ".join(extra))

    # The other side of the pack: the Geyser mapping. A real item with an icon in
    # the pack and no definition here becomes the vanilla item on mobile (the
    # backpack would appear as a regular chest, with no error).
    mapping_path = os.path.join(os.path.dirname(args.pack), "nds-ui.json")
    if os.path.exists(mapping_path):
        with open(mapping_path, encoding="utf-8") as fh:
            mapping = json.load(fh)
        mapped = set()
        for base, defs in (mapping.get("items") or {}).items():
            for d in defs:
                if d.get("model", "").startswith("nascerdosol:icons/"):
                    mapped.add(d["model"][len("nascerdosol:icons/"):])
                # The atlas key must exist in item_texture.json, or the item ends
                # up with no icon (and Geyser gives no warning).
                icon = (d.get("bedrock_options") or {}).get("icon")
                if icon and icon not in {f"nds.{n}" for n in have}:
                    problems.append(f"mapping points to an icon outside the atlas: {icon} ({base})")
        for name in sorted(reals()):
            if name not in mapped:
                problems.append(f"real item without a Geyser definition: {name}")
        if mapped - have:
            problems.append("mapping for an icon missing from the pack: " + ", ".join(sorted(mapped - have)))
    elif reals():
        problems.append(f"real item without a Geyser mapping (expected {mapping_path})")

    if problems:
        for p in problems:
            print("FAILED:", p)
        return 1

    print(f"ok: {len(have)} textures, {len(want)} names referenced in code, "
          f"{len(board)} on the sheet")
    return 0


def reals():
    """Names of real (inventory) items that the pack maps — from the builder."""
    sys.path.insert(0, HERE)
    import build_bedrock_ui_pack as b  # noqa: PLC0415

    return set(b.ITEM_MODELS)


if __name__ == "__main__":
    sys.exit(main())
