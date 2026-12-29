#!/usr/bin/env python3
"""Check parity between the jar catalogue and the two packs.

## Why this file exists

The Java item needs **three** files in the pack not to become a purple cube:
the texture, the definition (`items/<id>.json`, which `item_model` references)
and the model (`models/item/<id>.json`). On mobile Geyser needs the mapping and
the texture in the Bedrock atlas. None of that is compiled together: it is easy
to add an item to `Items.java`, forget one of the three files and only find out
when a player complains.

This script reads the ids straight from `Items.java` and fails if any are missing
from the packs, or if a JSON points to the wrong namespace.

## Usage

    python3 check.py

Run after `build.py` (Java) and `bedrock-mounts-pack/build.py` (Bedrock).
"""

import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
JAVA_SRC = os.path.join(
    HERE, "..", "..", "..", "..", "..", "modules", "common", "src", "main", "java",
    "dev", "giomartins", "minecraft", "ndscommon", "Items.java",
)
BEDROCK_DIST = os.path.join(HERE, "..", "bedrock-mounts-pack", "dist")


def item_ids():
    """Catalogue ids, in the order they appear in Items.java."""
    with open(JAVA_SRC, encoding="utf-8") as handle:
        source = handle.read()
    return re.findall(r"add\(map,\s*([A-Z_]+),", source)


def read_json(path):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def main():
    failures = []
    missing = []
    ids = item_ids()
    if not ids:
        print("error: no ids found in Items.java", file=sys.stderr)
        return 1

    for ident in ids:
        name = ident.lower()
        png = os.path.join(HERE, "assets", "ndscommon", "textures", "item", name + ".png")
        definition = os.path.join(HERE, "assets", "ndscommon", "items", name + ".json")
        model = os.path.join(HERE, "assets", "ndscommon", "models", "item", name + ".json")
        for path in (png, definition, model):
            if not os.path.isfile(path):
                missing.append(f"{name}: missing {os.path.relpath(path, HERE)}")
                continue
        if os.path.isfile(definition):
            got = read_json(definition).get("model", {}).get("model")
            if got != f"ndscommon:item/{name}":
                failures.append(f"{name}: definition points to {got!r}")
        if os.path.isfile(model):
            got = read_json(model).get("textures", {}).get("layer0")
            if got != f"ndscommon:item/{name}":
                failures.append(f"{name}: model points to {got!r}")

    bedrock_pack = os.path.join(BEDROCK_DIST, "nds-mounts.mcpack")
    mapping_path = os.path.join(BEDROCK_DIST, "nds-mounts.json")
    if not os.path.isfile(mapping_path) or not os.path.isfile(bedrock_pack):
        missing.append("Bedrock: run `python3 ../bedrock-mounts-pack/build.py`")
    else:
        mapping = read_json(mapping_path)
        mapped = {
            entry.get("model")
            for entries in mapping.get("items", {}).values()
            for entry in entries
        }
        for ident in ids:
            name = ident.lower()
            if f"ndscommon:{name}" not in mapped:
                failures.append(f"{name}: no entry in the Geyser mapping")

    if missing:
        for line in missing:
            print(f"MISSING {line}", file=sys.stderr)
    if failures:
        for line in failures:
            print(f"ERROR   {line}", file=sys.stderr)
    if missing or failures:
        return 1

    print(f"ok: {len(ids)} items with texture, definition, model and mapping")
    return 0


if __name__ == "__main__":
    sys.exit(main())
