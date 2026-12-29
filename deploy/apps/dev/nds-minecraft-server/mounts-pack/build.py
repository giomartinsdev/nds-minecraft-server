#!/usr/bin/env python3
"""Package the Java mounts pack into a zip for inspection/manual delivery.

## What this pack is

`pack.yml` + `assets/ndscommon/` in CraftEngine pack format. The `mounts-pack`
initContainer builds the tree on the PVC from the ConfigMap (kustomization.yaml)
and CraftEngine merges the assets into the single pack it already hosts, so
the Java player downloads nothing extra.

## The three files per item

The `minecraft:item_model` component (Paper 26.3) points to the DEFINITION:

    assets/ndscommon/items/<id>.json       {"model":{"type":"minecraft:model","model":"ndscommon:item/<id>"}}
    assets/ndscommon/models/item/<id>.json {"parent":"minecraft:item/generated","textures":{"layer0":"ndscommon:item/<id>"}}
    assets/ndscommon/textures/item/<id>.png

Missing any of the three is the purple cube on the client with the pack. After
generating, `python3 check.py` compares the ids from `Items.java` against the
three files and the Geyser mapping.

## Build

    python3 build.py            # -> dist/nds-mounts.zip
    python3 check.py            # -> checks both packs

The source PNG is 1024x1024 with a transparent background; this folder keeps the
16x16 version (the size of a vanilla item) already scaled down. Changing the art
means replacing the PNG and running it again.
"""

import os
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
DIST = os.path.join(HERE, "dist")
OUT = os.path.join(DIST, "nds-mounts.zip")


def main():
    os.makedirs(DIST, exist_ok=True)
    with zipfile.ZipFile(OUT, "w", zipfile.ZIP_DEFLATED) as archive:
        for root, _, files in os.walk(HERE):
            if os.path.abspath(root).startswith(os.path.abspath(DIST)):
                continue
            for name in sorted(files):
                if not name.endswith((".json", ".yml", ".png")):
                    continue
                path = os.path.join(root, name)
                archive.write(path, os.path.relpath(path, HERE))
    size = os.path.getsize(OUT)
    print(f"{OUT}: {size} bytes")


if __name__ == "__main__":
    main()
