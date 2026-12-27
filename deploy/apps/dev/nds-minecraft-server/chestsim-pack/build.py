#!/usr/bin/env python3
"""Gera o pack JAVA (CraftEngine) dos baús melhorados, pipe e wrench.

Mesmo contrato do mounts-pack: para cada item customizado existem TRÊS arquivos
em `resourcepack/assets/ndschestsimprovements/`:

    items/<id>.json       {"model":{"type":"minecraft:model","model":"ndschestsimprovements:item/<id>"}}
    models/item/<id>.json {"parent":"minecraft:item/generated","textures":{"layer0":"ndschestsimprovements:item/<id>"}}
    textures/item/<id>.png

O namespace TEM que ser `ndschestsimprovements`: é o que
`new NamespacedKey(plugin, id)` produz a partir do nome do plugin no Paper.

Também gera os modelos de bloco por tier (`models/block/chest_<tier>.json`)
para o CraftEngine/ResourcePack usar quando o bloco for exposto com modelo
próprio. As texturas são 16x16 (tamanho de item vanilla) e o script é
determinístico: rodar de novo não muda bytes.
"""
import json
import os
import struct
import zlib

HERE = os.path.dirname(os.path.abspath(__file__))
NS = "ndschestsimprovements"
ASSETS = os.path.join(HERE, "resourcepack", "assets", NS)

ITEMS = [
    ("chest_copper", "Baú de Cobre", (184, 115, 51), (110, 65, 25), (240, 190, 120), 7001),
    ("chest_iron", "Baú de Ferro", (196, 202, 208), (110, 116, 124), (245, 248, 250), 7002),
    ("chest_gold", "Baú de Ouro", (245, 200, 50), (150, 110, 20), (255, 240, 160), 7003),
    ("chest_diamond", "Baú de Diamante", (70, 215, 225), (25, 120, 130), (210, 255, 255), 7004),
    ("chest_netherite", "Baú de Netherita", (55, 50, 55), (20, 18, 22), (130, 120, 125), 7005),
    ("pipe", "Pipe", (150, 155, 165), (70, 75, 85), (225, 230, 238), 7006),
    ("wrench", "Wrench", (200, 60, 60), (90, 20, 20), (250, 200, 200), 7007),
]


def png_bytes(pixels):
    """pixels: list of 16 rows of 16 (r,g,b,a) tuples."""
    raw = b""
    for row in pixels:
        raw += b"\x00" + b"".join(bytes(px) for px in row)

    def chunk(kind, data):
        return (struct.pack(">I", len(data)) + kind + data +
                struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF))

    ihdr = struct.pack(">IIBBBBB", 16, 16, 8, 6, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) +
            chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


def chest_pixels(base, dark, light):
    px = [[None] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            c = base
            if x in (0, 15) or y in (0, 15):
                c = dark
            elif y in (4, 5):
                c = dark
            elif 7 <= x <= 8 and 3 <= y <= 7:
                c = light
            elif (x + y) % 7 == 0:
                c = tuple(max(0, v - 12) for v in base)
            px[y][x] = (c[0], c[1], c[2], 255)
    return px


def pipe_pixels(base, dark, light):
    px = [[(0, 0, 0, 0)] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            if 5 <= x <= 10 and 1 <= y <= 14 or 1 <= x <= 14 and 5 <= y <= 10:
                c = light if (x in (7, 8) or y in (7, 8)) else base
                if x in (5, 10) or y in (5, 10) or x in (1, 14) or y in (1, 14):
                    c = dark
                px[y][x] = (c[0], c[1], c[2], 255)
    return px


def wrench_pixels(base, dark, light):
    px = [[(0, 0, 0, 0)] * 16 for _ in range(16)]
    for y in range(16):
        for x in range(16):
            if 2 <= x + y <= 8 and abs(x - y) <= 2:
                if abs(x - y) == 2 or x + y in (2, 8):
                    px[y][x] = (dark[0], dark[1], dark[2], 255)
                else:
                    px[y][x] = (base[0], base[1], base[2], 255)
            if x >= 10 and y <= 5 and abs(x - y - 6) <= 2:
                px[y][x] = (light[0], light[1], light[2], 255)
    return px


def write(path, content, binary=False):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    mode = "wb" if binary else "w"
    with open(path, mode) as f:
        f.write(content)


def main():
    write(os.path.join(HERE, "pack.yml"),
          "author: gio\nversion: 1.0\ndescription: NDS - baús melhorados, pipes e wrench\n"
          f"namespace: {NS}\nenable: true\n")
    for item_id, name, base, dark, light, cmd in ITEMS:
        if item_id.startswith("chest_"):
            px = chest_pixels(base, dark, light)
        elif item_id == "pipe":
            px = pipe_pixels(base, dark, light)
        else:
            px = wrench_pixels(base, dark, light)
        png = png_bytes(px)
        write(os.path.join(ASSETS, "textures", "item", item_id + ".png"), png, binary=True)
        write(os.path.join(ASSETS, "items", item_id + ".json"),
              json.dumps({"model": {"type": "minecraft:model",
                                    "model": f"{NS}:item/{item_id}"}}, indent=2) + "\n")
        write(os.path.join(ASSETS, "models", "item", item_id + ".json"),
              json.dumps({"parent": "minecraft:item/generated",
                          "textures": {"layer0": f"{NS}:item/{item_id}"}}, indent=2) + "\n")

    # Block models per chest tier (craftengine/block model source of truth).
    for item_id, name, base, dark, light, cmd in ITEMS:
        if not item_id.startswith("chest_"):
            continue
        tier = item_id[len("chest_"):]
        # Reuse the same 16x16 texture for top/side/front so the block model is
        # complete even if the block renderer is wired later.
        for suffix in ("top", "side", "front"):
            write(os.path.join(ASSETS, "textures", "block", f"chest_{tier}_{suffix}.png"),
                  png_bytes(chest_pixels(base, dark, light)), binary=True)
        model = {
            "parent": "minecraft:block/cube_bottom_top",
            "textures": {
                "top": f"{NS}:block/chest_{tier}_top",
                "side": f"{NS}:block/chest_{tier}_side",
                "front": f"{NS}:block/chest_{tier}_front",
                "bottom": f"{NS}:block/chest_{tier}_top",
                "particle": f"{NS}:block/chest_{tier}_side",
            },
        }
        write(os.path.join(ASSETS, "models", "block", f"chest_{tier}.json"),
              json.dumps(model, indent=2) + "\n")

    # Sanity: every item has the three files.
    for item_id, *_ in ITEMS:
        for rel in (f"items/{item_id}.json", f"models/item/{item_id}.json",
                    f"textures/item/{item_id}.png"):
            path = os.path.join(ASSETS, rel)
            if not os.path.isfile(path):
                raise SystemExit(f"faltando {path}")
    print(f"{NS}: {len(ITEMS)} itens + modelos de bloco gerados em {HERE}")


if __name__ == "__main__":
    main()
