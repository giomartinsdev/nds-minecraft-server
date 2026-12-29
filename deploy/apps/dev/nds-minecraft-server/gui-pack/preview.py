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

Output: `/tmp/nds-v2-preview.png`, scaled 3x. Changed `make_gui.py`? Run both.
Changed the seed (`modules/api/internal/postgres/seed.sql`)? Update `ITEMS`
here, or the mock shows the old layout.
"""

import os
import urllib.request

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
ART = os.path.join(HERE, "assets/nascerdosol/textures/gui/nds_home.png")
OUT = "/tmp/nds-v2-preview.png"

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


def main():
    art = Image.open(ART).convert("RGBA")
    canvas = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    canvas.alpha_composite(art.crop((0, 0, W, H)), (0, 0))

    # The "NASCER DO SOL" title is already drawn into the home art.
    text(canvas, 8, 128, "Inventory", (64, 64, 64))

    for slot, material in ITEMS.items():
        canvas.alpha_composite(icon(material), (8 + 18 * (slot % 9), 18 + 18 * (slot // 9)))

    canvas.resize((W * SCALE, H * SCALE), Image.NEAREST).save(OUT)
    print(OUT)


if __name__ == "__main__":
    main()
