#!/usr/bin/env python3
"""Build the Bedrock pack and the Geyser mapping for the mounts.

## Why there are TWO artifacts

The Java pack (CraftEngine) uses `minecraft:item_model`, which Bedrock does
not recognize, and Geyser **does not convert** Java packs to Bedrock. On mobile,
then:

- `nds-mounts.mcpack` — the 16x16 textures in the item atlas, installed in
  `plugins/Geyser-Spigot/packs/`;
- `nds-mounts.json` — the `custom_mappings` mapping that teaches Geyser to swap
  the Java item (material + `item_model` + CMD) for the Bedrock item.

Without the mapping, the gold saddle on mobile is a regular saddle; without the
pack, the item shows a missing texture.

## How Java identifies the item

`NDSCommon` applies `item_model = ndscommon:<id>` and a stable
`custom_model_data`. The mapping matches by MODEL, the same criterion as the
`/nds` backpack — the CMD remains as a second key for a client that only
understands the v1 vocabulary.

## Build and publish

    python3 build.py
    # -> dist/nds-mounts.mcpack
    # -> dist/nds-mounts.json

The `bedrock-mounts-pack` initContainer copies both on every boot. **Bump
PACK_VERSION on every content change**: the Bedrock client caches by
UUID+version and reuses the cache.
"""

import json
import os
import shutil
import uuid
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
JAVA_PACK = os.path.join(HERE, "..", "mounts-pack")
TEXTURES = os.path.join(JAVA_PACK, "assets", "ndscommon", "textures", "item")
DIST = os.path.join(HERE, "dist")

PACK_UUID_NS = uuid.UUID("2f7a9c33-51d8-4b6e-9c04-7a1e5b3d8e21")
PACK_NAME = "NDS Montarias"
PACK_VERSION = [1, 0, 0]

# (pack id, base Java material, display name in Bedrock).
ITEMS = [
    ("gold_saddle", "minecraft:saddle", "Sela de Ouro"),
    ("diamond_saddle", "minecraft:saddle", "Sela de Diamante"),
    ("supreme_apple", "minecraft:apple", "Maçã Dourada Suprema"),
    ("golden_seed", "minecraft:wheat_seeds", "Semente de Ouro"),
    ("golden_wheat", "minecraft:wheat", "Trigo Dourado"),
    ("golden_bone", "minecraft:bone", "Osso Dourado"),
    ("golden_honeycomb", "minecraft:honeycomb", "Favo Dourado"),
    ("golden_kelp", "minecraft:seagrass", "Alga Dourada"),
    ("star_membrane", "minecraft:phantom_membrane", "Membrana Estelar"),
]


def build():
    os.makedirs(DIST, exist_ok=True)
    build_dir = os.path.join(DIST, "pack")
    if os.path.isdir(build_dir):
        shutil.rmtree(build_dir)
    items_dir = os.path.join(build_dir, "textures", "items")
    os.makedirs(items_dir, exist_ok=True)

    manifest = {
        "format_version": 2,
        "header": {
            "name": PACK_NAME,
            "description": "Nascer do Sol saddles and taming items.",
            "uuid": str(uuid.uuid5(PACK_UUID_NS, "header")),
            "version": PACK_VERSION,
            "min_engine_version": [1, 21, 0],
        },
        "modules": [
            {
                "type": "resources",
                "uuid": str(uuid.uuid5(PACK_UUID_NS, "resources")),
                "version": PACK_VERSION,
            }
        ],
    }
    with open(os.path.join(build_dir, "manifest.json"), "w") as handle:
        json.dump(manifest, handle, indent=2, ensure_ascii=False)
        handle.write("\n")

    texture_data = {}
    for item_id, _, _ in ITEMS:
        source = os.path.join(TEXTURES, item_id + ".png")
        if not os.path.isfile(source):
            raise SystemExit(f"missing texture: {source}")
        shutil.copyfile(source, os.path.join(items_dir, item_id + ".png"))
        texture_data[f"nds.{item_id}"] = {"textures": [f"textures/items/{item_id}"]}

    with open(os.path.join(build_dir, "textures", "item_texture.json"), "w") as handle:
        json.dump(
            {
                "resource_pack_name": "nds_mounts",
                "texture_name": "atlas.items",
                "texture_data": texture_data,
            },
            handle,
            indent=2,
        )
        handle.write("\n")

    mcpack = os.path.join(DIST, "nds-mounts.mcpack")
    with zipfile.ZipFile(mcpack, "w", zipfile.ZIP_DEFLATED) as archive:
        for root, _, files in os.walk(build_dir):
            for name in sorted(files):
                path = os.path.join(root, name)
                archive.write(path, os.path.relpath(path, build_dir))

    mapping = {"format_version": 2, "items": {}}
    for item_id, material, display in ITEMS:
        mapping["items"].setdefault(material, []).append(
            {
                "type": "definition",
                "model": f"ndscommon:{item_id}",
                "bedrock_identifier": f"nds:{item_id}",
                "display_name": display,
                "bedrock_options": {
                    "icon": f"nds.{item_id}",
                    "creative_category": "items",
                },
            }
        )

    mapping_path = os.path.join(DIST, "nds-mounts.json")
    with open(mapping_path, "w") as handle:
        json.dump(mapping, handle, indent=2, ensure_ascii=False)
        handle.write("\n")

    # The intermediate tree does not need to go to git: the initContainer copies the
    # `.mcpack` (which is already the zip) and the mapping. Leaving `dist/pack/`
    # behind would dirty the status with dozens of files nobody reads.
    shutil.rmtree(build_dir, ignore_errors=True)

    print(f"{mcpack}: {os.path.getsize(mcpack)} bytes")
    print(f"{mapping_path}: {os.path.getsize(mapping_path)} bytes")


if __name__ == "__main__":
    build()
