#!/usr/bin/env python3
"""Mock do /nds como o cliente Java desenha: arte + ícones + título.

Não é teste e não vai para o pack: é a forma de OLHAR o menu sem abrir o jogo.
Compõe a janela de 176x222 com os ícones do seed do `nds` e escreve o título e
o rótulo "Inventory" com a fonte ASCII da 1.21.4, nas mesmas posições que o
cliente usa (o rótulo é desenhado PELO JOGO em cima da arte — o mock reproduz
isso para conferir se ele fica legível na faixa clara).

Requer Pillow e rede (baixa texturas/fonte da 1.21.4 para /tmp). Uso:

    /usr/bin/python3 gui-pack/preview.py

Saída: `/tmp/nds-v2-preview.png`, ampliado 3x. Mexeu no `make_gui.py`? Rode os
dois. Mexeu no seed (`apps/minecraft-api/internal/postgres/seed.sql`)? Atualize
`ITEMS` aqui, senão o mock mostra o layout antigo.
"""

import os
import urllib.request

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
ART = os.path.join(HERE, "assets/nascerdosol/textures/gui/menu.png")
OUT = "/tmp/nds-v2-preview.png"

BASE = "https://raw.githubusercontent.com/InventivetalentDev/minecraft-assets/1.21.4/assets/minecraft"
CACHE = "/tmp/nds-preview-cache"
W, H = 176, 222
SCALE = 3

os.makedirs(CACHE, exist_ok=True)

# Seed do nds: slot -> material. O baú é entidade (não tem textura de item),
# então usa a face do atlas; a cabeça usa a face do Steve.
ITEMS = {
    4: "paper",
    20: "player_head",
    21: "gold_block",
    23: "heart_of_the_sea",
    24: "iron_pickaxe",
    29: "emerald",
    30: "chest",
    32: "ender_chest",
    33: "bell",
}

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
    path, box = SOURCES[material]
    image = fetch(path, path.replace("/", "_"))
    if box:
        image = image.crop(box)
    return image.resize((16, 16), Image.NEAREST)


# Fonte ASCII do vanilla: 16x16 células de 8x8, Latin-1 (0x00..0xFF).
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

    # O ☀ real vem de outra página da fonte; 8px de desenho bastam no mock.
    draw = ImageDraw.Draw(canvas, "RGBA")
    cx, cy = 15, 9
    for dx, dy in [(-1, -1), (0, -1), (-1, 0), (0, 0), (1, 0), (-1, 1), (0, 1), (1, 1)]:
        draw.point((cx + dx, cy + dy), fill=(255, 178, 40, 255))
    for dx, dy in [(-3, 0), (2, 0), (0, -3), (0, 2), (-2, -2), (1, -2), (-2, 1), (1, 1)]:
        draw.point((cx + dx, cy + dy), fill=(255, 210, 90, 220))

    # Título na baseline do cliente (topo da linha em y=6); a página começa em
    # x=12, que é onde o glyph termina depois dos espaços negativos.
    cursor = text(canvas, 24, 6, "Nascer do Sol ", (255, 255, 85), bold=True)
    cursor = text(canvas, cursor, 6, "\u203a ", (85, 85, 85))
    text(canvas, cursor, 6, "Menu", (255, 255, 255))
    text(canvas, 8, 128, "Inventory", (64, 64, 64))

    for slot, material in ITEMS.items():
        canvas.alpha_composite(icon(material), (8 + 18 * (slot % 9), 18 + 18 * (slot // 9)))

    canvas.resize((W * SCALE, H * SCALE), Image.NEAREST).save(OUT)
    print(OUT)


if __name__ == "__main__":
    main()
