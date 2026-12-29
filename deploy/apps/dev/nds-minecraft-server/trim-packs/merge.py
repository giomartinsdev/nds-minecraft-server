#!/usr/bin/env python3
"""Build the trim packs (elytra, shields, swords, spears) into ONE datapack and
TWO CraftEngine resource packs.

## Why not copy the zips as they came

The four packs touch the SAME two vanilla files:

  * `assets/minecraft/atlases/items.json` — the item atlas sprite list. Whoever
    arrives last overwrites the others' atlas, and the trims for the other
    items become broken textures.
  * `data/minecraft/tags/item/trimmable_armor.json` — the tag that says what the
    smithing table accepts. Elytra, swords and spears each write their own, and
    only the last would survive.

So the script UNIONS the two and copies the rest as-is. The rest does not
collide: checked with `find | sort | uniq -d` across the four zips — only those
two.

## Why at boot, not in git

That is ~2,800 files / ~12 MB of models and textures. ConfigMap caps at 1 MiB
and the volume is a PVC: committing this bloats the repo and does not fit in
the manifest. Modrinth zips are versioned and immutable (the URL carries the
version hash), so downloading at boot is reproducible and stays cached on the PVC.

## Output

  /data/world/datapacks/nds_trims.zip         (data/, loaded by Paper)
  /data/.datapacks/nds_trims.zip              (stash, survives a reset)
  /data/plugins/CraftEngine/resources/nds-trims-mc      (assets/minecraft)
  /data/plugins/CraftEngine/resources/nds-trims-kspack  (assets/kspack)

The two CraftEngine packs exist because `pack.yml` declares ONE `namespace`;
splitting them guarantees `assets/minecraft` and `assets/kspack` each go into
their own. CraftEngine merges both into the single pack it already hosts.
"""

import json
import os
import shutil
import subprocess
import sys
import urllib.request
import zipfile

# Fixed versions (26.3). Changing here means bumping all four at once.
SOURCES = [
    ("goats_elytra_trims",
     "https://cdn.modrinth.com/data/hq6P7QbI/versions/Jb2R9BTO/goats_elytra_trims.zip"),
    ("ks_tiered_shields",
     "https://cdn.modrinth.com/data/uTtoJYEu/versions/KoQhJ49z/ks_tiered_shields_26.3.zip"),
    ("sword_trims",
     "https://cdn.modrinth.com/data/7FeSRrUo/versions/lfTSz69m/sword_trims_26.3.zip"),
    ("ks_spear_trims",
     "https://cdn.modrinth.com/data/VPX1zQWE/versions/qlZt6yqC/ks_spear_trims_26.3.zip"),
]

TAG = "data/minecraft/tags/item/trimmable_armor.json"
ATLAS = "assets/minecraft/atlases/items.json"

# Paper 26.3 data pack format (the same one Terralith/nds_balance use).
PACK_FORMAT = 121


def download(name, url, cache):
    os.makedirs(cache, exist_ok=True)
    path = os.path.join(cache, name + ".zip")
    if os.path.isfile(path) and zipfile.is_zipfile(path):
        return path
    tmp = path + ".tmp"
    print(f"downloading {name}...", flush=True)
    with urllib.request.urlopen(url, timeout=90) as response, open(tmp, "wb") as out:
        shutil.copyfileobj(response, out)
    if not zipfile.is_zipfile(tmp):
        os.remove(tmp)
        raise RuntimeError(f"download is not a valid zip: {url}")
    os.replace(tmp, path)
    return path


def collect(paths):
    """Read the four zips and return (data files, asset files)."""
    tag_values = []
    atlas_sources = []
    data, assets = {}, {}
    for path in paths:
        with zipfile.ZipFile(path) as zf:
            for info in zf.infolist():
                name = info.filename
                if info.is_dir():
                    continue
                raw = zf.read(name)
                if name == TAG:
                    for value in json.loads(raw).get("values", []):
                        if value not in tag_values:
                            tag_values.append(value)
                elif name == ATLAS:
                    for source in json.loads(raw).get("sources", []):
                        if source not in atlas_sources:
                            atlas_sources.append(source)
                elif name.startswith("data/"):
                    data[name] = raw
                elif name.startswith("assets/"):
                    assets[name] = raw
    data[TAG] = json.dumps({"values": tag_values}, indent=2).encode()
    data["pack.mcmeta"] = json.dumps(
        {"pack": {"description": "NDS trims: elytra, shields, swords and spears",
                  "min_format": PACK_FORMAT, "max_format": PACK_FORMAT}},
        indent=2).encode()

    # The sword pack atlas lists pickaxe/axe/shovel/mace textures that only exist
    # in neighboring packs (picaxe-trims, axe-trims, ...). Referencing a PNG that
    # did not come makes the client log a missing sprite; since we only install
    # sword and spear here, prune what does not exist.
    for source in atlas_sources:
        if source.get("type") != "minecraft:paletted_permutations":
            continue
        kept = []
        for texture in source.get("textures", []):
            namespace, _, path = texture.partition(":")
            if not path:
                namespace, path = "minecraft", namespace
            if namespace == "minecraft" or f"assets/{namespace}/textures/{path}.png" in assets:
                kept.append(texture)
            else:
                print(f"atlas: skipping missing texture {texture}", flush=True)
        source["textures"] = kept

    assets[ATLAS] = json.dumps({"sources": atlas_sources}, indent=2).encode()
    return data, assets


def write_zip(entries, path):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED) as zf:
        for name in sorted(entries):
            zf.writestr(name, entries[name])
    os.replace(tmp, path)


def write_pack(root, namespace, description, assets):
    tmp = root + ".tmp"
    if os.path.isdir(tmp):
        shutil.rmtree(tmp)
    os.makedirs(os.path.join(tmp, "resourcepack"))
    for name, raw in assets.items():
        dest = os.path.join(tmp, "resourcepack", *name.split("/"))
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        with open(dest, "wb") as out:
            out.write(raw)
    with open(os.path.join(tmp, "pack.yml"), "w", encoding="utf-8") as out:
        out.write("author: gio\nversion: '1.0'\n")
        # `json.dumps` produces a quoted YAML scalar — the description has a
        # colon and, without quotes, YAML would read it as a map.
        out.write(f"description: {json.dumps(description, ensure_ascii=False)}\n")
        out.write(f"namespace: {namespace}\nenable: true\n")
    # Atomic swap: the old pack only disappears after the new one is ready. An
    # error midway (full disk, weird JSON) leaves the server with the previous
    # pack instead of no pack at all.
    old = root + ".old"
    if os.path.isdir(old):
        shutil.rmtree(old)
    if os.path.isdir(root):
        os.rename(root, old)
    os.rename(tmp, root)
    if os.path.isdir(old):
        shutil.rmtree(old)
    return len(assets)


def chown(path):
    """The server runs as uid 1000; the initContainer as root."""
    # `check=False` and silent stderr: a denied chown (e.g. testing outside the
    # container) cannot crash the boot or flood the log.
    subprocess.run(["chown", "-R", "1000:1000", path],
                   check=False, stderr=subprocess.DEVNULL)


def main():
    root = sys.argv[1] if len(sys.argv) > 1 else "/"
    cache = os.path.join(root, "data/.trim-cache")
    rp_root = os.path.join(root, "data/plugins/CraftEngine/resources")

    try:
        paths = [download(name, url, cache) for name, url in SOURCES]
    except Exception as error:  # noqa: BLE001 - without network the server still boots
        print(f"ERROR: could not download the trim packs: {error}", file=sys.stderr)
        print("keeping the previous pack (if any)", file=sys.stderr)
        return 0

    try:
        data, assets = collect(paths)

        data_out = os.path.join(root, "data/world/datapacks/nds_trims.zip")
        write_zip(data, data_out)
        write_zip(data, os.path.join(root, "data/.datapacks/nds_trims.zip"))
        print(f"datapack: {len(data)} files in {data_out}", flush=True)

        vanilla = {n: b for n, b in assets.items() if n.startswith("assets/minecraft/")}
        kspack = {n: b for n, b in assets.items() if n.startswith("assets/kspack/")}
        write_pack(os.path.join(rp_root, "nds-trims-mc"), "minecraft",
                   "NDS trims: elytra", vanilla)
        write_pack(os.path.join(rp_root, "nds-trims-kspack"), "kspack",
                   "NDS trims: shields, swords and spears", kspack)
        print(f"resource pack: {len(vanilla)} assets minecraft + "
              f"{len(kspack)} assets kspack", flush=True)
    except Exception as error:  # noqa: BLE001 - boot must not depend on the CDN
        print(f"ERROR: could not build the trim packs: {error}", file=sys.stderr)
        print("keeping the previous pack (if any)", file=sys.stderr)
        return 0

    for path in (data_out, os.path.join(root, "data/.datapacks"),
                 os.path.join(rp_root, "nds-trims-mc"),
                 os.path.join(rp_root, "nds-trims-kspack")):
        chown(path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
