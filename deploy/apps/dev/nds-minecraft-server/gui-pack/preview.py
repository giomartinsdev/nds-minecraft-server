#!/usr/bin/env python3
"""Mock of `/nds` as the Java client draws it: art + icons + title.

Not a test and not shipped in the pack: it is a way to LOOK at the menu without
opening the game. Composes the 176x222 window with the icons from the `nds`
seed and writes the title and the "Inventory" label using the 1.21.4 ASCII
font, at the same positions the client uses (the label is drawn BY THE GAME
over the art — the mock reproduces that to check it stays readable on the light
strip).

Requires Pillow and network access (downloads 1.21.4 textures/font to /tmp). Use:

    /usr/bin/python3 gui-pack/preview.py
    /usr/bin/python3 gui-pack/preview.py --admin

Output: `/tmp/nds-v2-preview.png` (or `/tmp/nds-admin-preview.png`), scaled 3x.
Changed `make_gui.py`? Run both. Changed the seed
(`modules/api/internal/postgres/seed.sql`)? Update `ITEMS`/`ADMIN_ITEMS` here,
or the mock shows the old layout.
"""

import os
import sys
import urllib.request

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
ART = os.path.join(HERE, "assets/nascerdosol/textures/gui/nds_home.png")
ADMIN_ART = os.path.join(HERE, "assets/nascerdosol/textures/gui/admin.png")
OUT = "/tmp/nds-v2-preview.png"
ADMIN_OUT = "/tmp/nds-admin-preview.png"

BASE = "https://raw.githubusercontent.com/InventivetalentDev/minecraft-assets/1.21.4/assets/minecraft"
CACHE = "/tmp/nds-preview-cache"
W, H = 176, 222
SCALE = 3

os.makedirs(CACHE, exist_ok=True)

# nds seed: slot -> material. The chest is an entity (no item texture),
# so it uses the atlas face; the head uses Steve's face.
# nds seed (3x3 grid): slot -> PNG name in `textures/item/icons/`.
ITEMS = {
    1: "perfil",
    4: "ranking",
    7: "coracao_central",
    19: "lojinha",
    22: "moeda_sol",
    25: "bau_virtual",
    37: "notificacoes",
    40: "voice",
    43: "pets",
}

# /ndsa seed (3x4 centered grid): slot -> material in SOURCES (or local icon).
ADMIN_ITEMS = {
    11: "compass",
    13: "command_block",
    15: "emerald",
    20: "heart_of_the_sea",
    22: "fire_charge",
    24: "name_tag",
    29: "iron_pickaxe",
    31: "shield",
    33: "bell",
    38: "writable_book",
    40: "bone",
    42: "ender_eye",
    45: "voltar",
    53: "fechar",
}

ICONS = os.path.join(HERE, "assets/nascerdosol/textures/item/icons")

SOURCES = {
    "paper": ("textures/item/paper.png", None),
    "gold_block": ("textures/block/gold_block.png", None),
    "emerald": ("textures/item/emerald.png", None),
    "heart_of_the_sea": ("textures/item/heart_of_the_sea.png", None),
    "chest": ("textures/entity/chest/normal.png", (28, 0, 42, 14)),
    "ender_chest": ("textures/entity/chest/ender.png", (28, 0, 42, 14)),
    "player_head": ("textures/entity/player/wide/steve.png", (8, 8, 16, 16)),
    "iron_pickaxe": ("textures/item/iron_pickaxe.png", None),
    "bell": ("textures/item/bell.png", None),
    "compass": ("textures/item/compass_16.png", None),
    "command_block": ("textures/block/command_block_side.png", None),
    "fire_charge": ("textures/item/fire_charge.png", None),
    "name_tag": ("textures/item/name_tag.png", None),
    "shield": ("textures/entity/shield/base.png", None),
    "writable_book": ("textures/item/writable_book.png", None),
    "bone": ("textures/item/bone.png", None),
    "ender_eye": ("textures/item/ender_eye.png", None),
}


def fetch(path, name):
    dest = os.path.join(CACHE, name)
    if not os.path.exists(dest):
        with urllib.request.urlopen(f"{BASE}/{path}", timeout=30) as response:
            open(dest, "wb").write(response.read())
    return Image.open(dest).convert("RGBA")


def icon(material):
    local = os.path.join(ICONS, material + ".png")
    if os.path.exists(local):
        return Image.open(local).convert("RGBA").resize((16, 16), Image.NEAREST)
    path, box = SOURCES[material]
    image = fetch(path, path.replace("/", "_"))
    if box:
        image = image.crop(box)
    return image.resize((16, 16), Image.NEAREST)


# Vanilla ASCII font: 16x16 cells of 8x8, Latin-1 (0x00..0xFF).
FONT = fetch("textures/font/ascii.png", "ascii.png").convert("RGBA")
assert FONT.size == (128, 128), FONT.size


def glyph(char, color):
    index = ord(char)
    cell = FONT.crop(
        ((index % 16) * 8, (index // 16) * 8, (index % 16) * 8 + 8, (index // 16) * 8 + 8)
    )
    px = cell.load()
    for y in range(8):
        for x in range(8):
            r, g, b, a = px[x, y]
            if a:
                px[x, y] = ((r * color[0]) // 255, (g * color[1]) // 255, (b * color[2]) // 255, a)
    return cell


def text(image, x, y, value, color, bold=False):
    cursor = x
    for char in value:
        cell = glyph(char, color)
        image.alpha_composite(cell, (cursor, y))
        if bold:
            image.alpha_composite(cell, (cursor + 1, y))
        cursor += 4 if char == " " else 6
    return cursor


def text_width(value):
    return sum(4 if char == " " else 6 for char in value)


def main():
    admin = "--admin" in sys.argv[1:]
    art_path = ADMIN_ART if admin else ART
    out_path = ADMIN_OUT if admin else OUT
    items = ADMIN_ITEMS if admin else ITEMS
    art = Image.open(art_path).convert("RGBA")
    canvas = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    canvas.alpha_composite(art.crop((0, 0, W, H)), (0, 0))

    if admin:
        # The admin art has no baked title: the client draws the breadcrumb
        # over the header strip. Preview the /ndsa gold title.
        title = "Central do admin"
        x = max(0, (W - text_width(title)) // 2)
        text(canvas, x, 5, title, (255, 215, 104), bold=True)
    else:
        # The "NASCER DO SOL" title is already drawn into the home art.
        pass
    text(canvas, 8, 128, "Inventory", (64, 64, 64))

    for slot, material in items.items():
        canvas.alpha_composite(icon(material), (8 + 18 * (slot % 9), 18 + 18 * (slot // 9)))

    canvas.resize((W * SCALE, H * SCALE), Image.NEAREST).save(out_path)
    print(out_path)


if __name__ == "__main__":
    main()
