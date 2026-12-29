#!/usr/bin/env python3
"""Build the Bedrock pack for the menu icons (`/nds` on mobile).

## Why this pack exists

The pack the **Java** client downloads is CraftEngine's, and it is Java format:
`assets/nascerdosol/items/<id>.json` + `models/item/<id>.json` + the
`minecraft:item_model` component. Geyser **does not convert** a Java pack to
Bedrock ("Geyser does not convert resource packs from the Java Edition format
into the Bedrock edition format", official wiki). Without this pack, every
`item_model` is discarded on mobile and the form button falls back to the
vanilla material texture. When that material has no Bedrock texture
(`heart_of_the_sea`, `bell`), the client renders the missing texture — the
purple-and-black cube.

## What it packages

The same PNGs the artist made for the sheet (`gui-pack/`), 32x32, now in
`textures/items/<name>.png` — the path Cumulus `FormImage.Type.PATH`
resolves. Each texture also goes into `textures/item_texture.json` (item atlas)
in case the client resolves by atlas instead of file.

`backpack` is included on purpose: it is a pack icon like the others, and
anyone opening the backpack on mobile must see the art, not the raw material.

## The two mechanisms (and why they are not the same)

- **Form button** (`/nds`) — Cumulus sends a texture path
  (`FormImage.Type.PATH`). There is no Java item behind it: the PNG just needs
  to exist at `textures/items/<name>.png`. That is the case for the 36 button icons.
- **Real inventory item** — the backpack is `CHEST` + `item_model`. Bedrock does
  not know `item_model`, so Geyser needs a **mapping**
  (`custom_mappings/nds-ui.json`) saying "this Java item + this model = this
  Bedrock item". Without it the backpack becomes a regular chest, with no error.

That is why the output is two files: `nds-ui.mcpack` (textures) and `nds-ui.json`
(mapping, only for the items in `ITEM_MODELS`). Mapping `minecraft:chest` does
not affect in-game chests: Geyser matches by `item_model`.

## How the plugin uses it

`Portal.texture(material, model)` maps the item's `model`
(`icons/coracao_zumbi`) to `textures/items/coracao_zumbi`, which is exactly
what this pack installs — and gives it precedence over the material. Without
the `model`, the per-material map still applies (vanilla icons).

## Build and publish

    python3 build_bedrock_ui_pack.py --out /tmp/bedrock-ui
    # -> nds-ui.mcpack      (+ manifest.json, item_texture.json)
    # -> nds-ui.json        (Geyser mapping)

The `.mcpack` goes to `plugins/Geyser-Spigot/packs/` and `nds-ui.json` to
`plugins/Geyser-Spigot/custom_mappings/`. Then:

    /geyser reload

New mapping and pack only take effect on each player's next join; `/geyser
reload` just ensures the server already knows them. The `bedrock-ui-pack`
initContainer in the Deployment makes both copies on every boot.

**Bump `PACK_VERSION` on every content change.** The Bedrock client caches the
pack by UUID+version: same version, it reuses the cache and the player keeps
seeing the previous content.
"""

import argparse
import json
import os
import sys
import uuid
import zipfile

# Stable namespace: changing this makes the client treat it as another pack
# (and re-download from scratch), which is what we want if the content changes owner.
PACK_UUID_NS = uuid.UUID("b3f0c1a2-7d64-4e18-9a51-2c6e8f4d1b07")
PACK_NAME = "NDS UI"
# 1.0.0 = the 37 menu icons. 1.1.0 = the backpack (real item, not a button).
# 1.2.0 = the next-page arrow (avancar) for pagination.
# 1.3.0 = the five new home icons (perfil, bau_virtual,
#         notificacoes, voice, pets).
PACK_VERSION = [1, 3, 0]

HERE = os.path.dirname(os.path.abspath(__file__))
# The artist's sheet is the single source: the Java pack and this one come from the same PNG.
ICONS_DIR = os.path.normpath(
    os.path.join(HERE, "..", "gui-pack", "assets", "nascerdosol", "textures", "item", "icons")
)
# The pack's own icon (the client tab): the central heart, which is the
# menu symbol.
PACK_ICON = "coracao_central.png"

# Real items (not form buttons) that get a sheet icon.
# `name in pack`: (base Java item, item_model the plugin applies, display name).
#
# The form button does NOT go here: it sends a texture path and has no Java
# item behind it. Including only what exists in the inventory avoids a mapping
# that would never match.
ITEM_MODELS = {
    # Backpack.java: `new ItemStack(Material.CHEST)` + the backpack model.
    "backpack": ("minecraft:chest", "nascerdosol:icons/backpack", "Mochila NDS"),
}


def icons(icons_dir):
    """Return (name, path) for each PNG, sorted — the order is stable in diffs."""
    found = []
    for name in sorted(os.listdir(icons_dir)):
        if name.endswith(".png"):
            found.append((name[:-4], os.path.join(icons_dir, name)))
    return found


def build(icons_dir, outdir):
    entries = icons(icons_dir)
    if not entries:
        raise SystemExit(f"no PNGs in {icons_dir}")
    os.makedirs(outdir, exist_ok=True)

    manifest = {
        "format_version": 2,
        "header": {
            "name": PACK_NAME,
            "description": "NDS menu icons for Bedrock players.",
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

    # The Bedrock item atlas. The key is arbitrary (`nds.<name>`), the value is the
    # path the client resolves — the same one the plugin sends in the form.
    texture_data = {
        f"nds.{name}": {"textures": [f"textures/items/{name}"]} for name, _ in entries
    }
    item_texture = {
        "resource_pack_name": "nds_ui",
        "texture_name": "atlas.items",
        "texture_data": texture_data,
    }

    pack_path = os.path.join(outdir, "nds-ui.mcpack")
    with zipfile.ZipFile(pack_path, "w", zipfile.ZIP_DEFLATED) as zf:
        zf.writestr("manifest.json", json.dumps(manifest, indent=2))
        zf.writestr("textures/item_texture.json", json.dumps(item_texture, indent=2))
        for name, path in entries:
            zf.write(path, f"textures/items/{name}.png")
        icon = os.path.join(icons_dir, PACK_ICON)
        if os.path.exists(icon):
            zf.write(icon, "pack_icon.png")

    # Mirror the JSONs outside the zip: that is what gets inspected without opening the package.
    with open(os.path.join(outdir, "manifest.json"), "w") as fh:
        json.dump(manifest, fh, indent=2, ensure_ascii=False)
    with open(os.path.join(outdir, "item_texture.json"), "w") as fh:
        json.dump(item_texture, fh, indent=2, ensure_ascii=False)

    # ---- Geyser mapping ---------------------------------------------------
    # Only REAL items need this. The form button receives a texture path
    # (`FormImage.Type.PATH`) and resolves directly in the pack; the inventory item
    # reaches Bedrock as the Java item + `item_model`, and the mapping teaches
    # Geyser to swap one for the other.
    #
    # Mapping `minecraft:chest` does NOT affect every chest: Geyser matches by
    # (Java item + `item_model`), so only the chest with `nascerdosol:icons/backpack`
    # — the backpack — becomes a custom item.
    mapping = {"format_version": 2, "items": {}}
    for name, _ in entries:
        defined = ITEM_MODELS.get(name)
        if defined is None:
            continue
        base, model, display = defined
        mapping["items"].setdefault(base, []).append(
            {
                "type": "definition",
                "model": model,
                "bedrock_identifier": f"nds:{name}",
                "display_name": display,
                # `icon` is the atlas key (`nds.<name>`), not the path: that is how
                # Bedrock links the `texture_data` above to the item.
                "bedrock_options": {"icon": f"nds.{name}", "creative_category": "items"},
            }
        )
    mapping_path = os.path.join(outdir, "nds-ui.json")
    with open(mapping_path, "w") as fh:
        json.dump(mapping, fh, indent=2, ensure_ascii=False)

    print(f"icons:   {len(entries)}")
    print(f"pack:    {pack_path} ({os.path.getsize(pack_path) // 1024} KB)")
    print(f"mapping: {mapping_path} ({len(mapping['items'])} Java item(s))")
    print("names:   " + ", ".join(name for name, _ in entries))
    return 0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--icons", default=ICONS_DIR, help="directory with the 32x32 PNGs")
    ap.add_argument("--out", default=os.path.join(HERE, "dist"), help="destination")
    args = ap.parse_args()
    if not os.path.isdir(args.icons):
        raise SystemExit(f"could not find the icons at {args.icons}")
    return build(args.icons, args.out)


if __name__ == "__main__":
    sys.exit(main())
