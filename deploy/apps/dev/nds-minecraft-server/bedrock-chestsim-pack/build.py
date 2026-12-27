#!/usr/bin/env python3
"""Monta o pack Bedrock e o mapping Geyser dos baús melhorados, pipe e wrench.

- `nds-chestsim.mcpack` -> plugins/Geyser-Spigot/packs/
- `nds-chestsim.json`   -> plugins/Geyser-Spigot/custom_mappings/

O mapping casa por `model` (`ndschestsimprovements:<id>`), o mesmo
`item_model` que o plugin aplica; o CMD 7001..7007 fica como segunda chave.
"""
import json
import os
import shutil
import uuid
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
JAVA_PACK = os.path.join(HERE, "..", "chestsim-pack")
TEXTURES = os.path.join(JAVA_PACK, "resourcepack", "assets", "ndschestsimprovements", "textures", "item")
DIST = os.path.join(HERE, "dist")

PACK_UUID_NS = uuid.UUID("6f2f3a4c-9d10-4d6e-b2a1-1f0e9c8b7a65")
PACK_NAME = "NDS Chests Improvements"
PACK_VERSION = [1, 0, 0]

ITEMS = [
    ("chest_copper", "minecraft:chest", "Baú de Cobre"),
    ("chest_iron", "minecraft:chest", "Baú de Ferro"),
    ("chest_gold", "minecraft:chest", "Baú de Ouro"),
    ("chest_diamond", "minecraft:chest", "Baú de Diamante"),
    ("chest_netherite", "minecraft:chest", "Baú de Netherita"),
    ("pipe", "minecraft:iron_bars", "Pipe"),
    ("wrench", "minecraft:shears", "Wrench"),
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
            "description": "Baús melhorados, pipes e wrench do Nascer do Sol.",
            "uuid": str(uuid.uuid5(PACK_UUID_NS, "header")),
            "version": PACK_VERSION,
            "min_engine_version": [1, 21, 0],
        },
        "modules": [
            {"type": "resources", "uuid": str(uuid.uuid5(PACK_UUID_NS, "resources")), "version": PACK_VERSION}
        ],
    }
    with open(os.path.join(build_dir, "manifest.json"), "w") as fh:
        json.dump(manifest, fh, indent=2, ensure_ascii=False)
        fh.write("\n")

    texture_data = {}
    for item_id, _, _ in ITEMS:
        src = os.path.join(TEXTURES, item_id + ".png")
        if not os.path.isfile(src):
            raise SystemExit(f"textura ausente: {src}")
        shutil.copyfile(src, os.path.join(items_dir, item_id + ".png"))
        texture_data[f"nds.{item_id}"] = {"textures": [f"textures/items/{item_id}"]}

    with open(os.path.join(build_dir, "textures", "item_texture.json"), "w") as fh:
        json.dump({"resource_pack_name": "nds_chestsim",
                   "texture_name": "atlas.items",
                   "texture_data": texture_data}, fh, indent=2)
        fh.write("\n")

    mcpack = os.path.join(DIST, "nds-chestsim.mcpack")
    with zipfile.ZipFile(mcpack, "w", zipfile.ZIP_DEFLATED) as archive:
        for root, _, files in os.walk(build_dir):
            for name in sorted(files):
                path = os.path.join(root, name)
                archive.write(path, os.path.relpath(path, build_dir))

    mapping = {"format_version": 2, "items": {}}
    for item_id, material, display in ITEMS:
        mapping["items"].setdefault(material, []).append({
            "type": "definition",
            "model": f"ndschestsimprovements:{item_id}",
            "bedrock_identifier": f"nds:{item_id}",
            "display_name": display,
            "bedrock_options": {"icon": f"nds.{item_id}", "creative_category": "items"},
        })
    mapping_path = os.path.join(DIST, "nds-chestsim.json")
    with open(mapping_path, "w") as fh:
        json.dump(mapping, fh, indent=2, ensure_ascii=False)
        fh.write("\n")

    shutil.rmtree(build_dir, ignore_errors=True)
    print(f"{mcpack}: {os.path.getsize(mcpack)} bytes")
    print(f"{mapping_path}: {os.path.getsize(mapping_path)} bytes")


if __name__ == "__main__":
    build()
